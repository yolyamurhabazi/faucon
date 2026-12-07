<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\Product;
use App\Models\Setting;
use App\Services\Discovery\PublicDiscoveryShellService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Http\Request;
use Tests\TestCase;

class PublicDiscoveryShellTest extends TestCase
{
    use DatabaseTransactions;

    protected function tearDown(): void
    {
        Setting::$features = null;
        cache()->forget('settings.'.Setting::$featuresName);
        parent::tearDown();
    }

    public function test_direct_discovery_page_renders_the_complete_ssr_shell(): void
    {
        $this->get('/projects')
            ->assertOk()
            ->assertSee('data-public-discovery-shell', false)
            ->assertSee('data-public-shell-center', false)
            ->assertSee('data-public-shell-right', false)
            ->assertSee('data-shell-loader', false)
            ->assertSee('public-discovery-loader__dots', false)
            ->assertSee('/assets/design_1/js/app.min.js', false)
            ->assertDontSee('appFooterArea', false);
    }

    public function test_same_route_returns_the_atomic_fragment_contract(): void
    {
        $response = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')->get('/projects?sort=newest');

        $response->assertOk()
            ->assertHeader('Content-Type', 'application/json')
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.module', 'ecosystem')
            ->assertJsonPath('meta.active_nav', 'ecosystem')
            ->assertJsonStructure([
                'data' => ['url', 'title', 'module', 'canonical'],
                'html' => ['center', 'right_rail'],
                'meta' => ['description', 'active_nav', 'scroll_key', 'assets' => ['styles', 'scripts']],
            ]);

        $this->assertStringContainsString('data-public-shell-center', $response->json('html.center'));
    }

    public function test_store_and_books_load_inside_the_center_with_their_scoped_assets(): void
    {
        $response = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')->get('/products');

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.module', 'store')
            ->assertJsonPath('meta.active_nav', 'store')
            ->assertJsonPath('meta.search.action', '/products')
            ->assertJsonPath('meta.search.value', '');

        $this->assertStringContainsString('data-public-shell-center', $response->json('html.center'));
        $this->assertStringContainsString('products-lists-header', $response->json('html.center'));
        $this->assertTrue(collect($response->json('meta.assets.styles'))->contains(
            fn ($asset) => str_contains($asset, '/assets/design_1/css/') && str_contains($asset, 'products_lists')
        ));
    }

    public function test_store_header_sidebar_and_contextual_search_use_the_same_shell_tab(): void
    {
        $page = $this->get('/projects');

        $page->assertOk()
            ->assertSee('data-shell-search', false)
            ->assertSee('data-shell-search-input', false)
            ->assertSee('action="/projects"', false)
            ->assertSee('href="/products"', false)
            ->assertSee('data-shell-module="store"', false)
            ->assertDontSee('js-cart-drawer-show', false);

        $shell = app(PublicDiscoveryShellService::class);
        $this->assertSame('/products', $shell->searchContext(Request::create('/products/example', 'GET'))['action']);
        $this->assertSame('/research', $shell->searchContext(Request::create('/research/example', 'GET'))['action']);
        $this->assertSame('/', $shell->searchContext(Request::create('/', 'GET'))['action']);
    }

    public function test_contextual_store_search_filters_books_immediately_through_the_fragment_contract(): void
    {
        $response = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')
            ->get('/products?search=Python%20Foundations');

        $response->assertOk()
            ->assertJsonPath('meta.search.action', '/products')
            ->assertJsonPath('meta.search.value', 'Python Foundations');

        $this->assertStringContainsString('Python Foundations: A Practical Guide', $response->json('html.center'));
        $this->assertStringNotContainsString('Leading Distributed Teams', $response->json('html.center'));
    }

    public function test_public_book_details_are_not_hidden_by_the_private_course_switch(): void
    {
        $product = Product::query()
            ->where('status', Product::$active)
            ->where('ordering', true)
            ->firstOrFail();

        $response = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')
            ->get('/products/'.$product->slug);

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.module', 'store')
            ->assertJsonPath('meta.active_nav', 'store');

        $this->assertStringContainsString(e($product->title), $response->json('html.center'));
        $this->assertStringNotContainsString(trans('update.private_content'), $response->json('html.center'));
    }

    public function test_home_fragment_contains_the_professional_feed_without_a_network_menu_item(): void
    {
        $response = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')->get('/?tab=latest');

        $response->assertOk()
            ->assertJsonPath('success', true)
            ->assertJsonPath('data.module', 'home')
            ->assertJsonPath('meta.active_nav', 'home');

        $this->assertStringContainsString('react-home-feed-root', $response->json('html.center'));
        $this->assertStringContainsString('react-home-feed-data', $response->json('html.center'));
        $this->assertStringNotContainsString('href="/network"', $response->getContent());
        $this->assertNotEmpty($response->json('meta.assets.scripts'));
        $this->assertTrue(collect($response->json('meta.assets.scripts'))->contains(fn ($asset) => str_contains($asset, '/build/assets/')));
        foreach ($response->json('meta.assets.scripts') as $asset) {
            $this->assertTrue(
                str_contains($asset, '/build/assets/') || str_contains($asset, '/assets/design_1/js/'),
                $asset
            );
        }

        $fallback = $this->withHeader(PublicDiscoveryShellService::FRAGMENT_HEADER, 'fragment')->get('/?tab=latest&react=0');
        $fallback->assertOk();
        $this->assertStringContainsString('data-social-network', $fallback->json('html.center'));
    }

    public function test_sensitive_and_transactional_routes_are_not_shell_eligible(): void
    {
        $shell = app(PublicDiscoveryShellService::class);

        foreach (['/login', '/panel', '/cart', '/course/example/learning', '/research/id/files/file/download', '/portfolio/person/pdf'] as $url) {
            $this->assertFalse($shell->isEligible(Request::create($url, 'GET')), $url);
        }

        foreach (['/', '/classes', '/course/example', '/research', '/projects/example', '/blog/example', '/network/posts/public-id', '/products', '/products/example'] as $url) {
            $this->assertTrue($shell->isEligible(Request::create($url, 'GET')), $url);
        }
    }

    public function test_login_opens_inside_the_public_discovery_shell(): void
    {
        $this->get('/login')->assertRedirect('/?auth=login');
        $this->get('/?auth=login')
            ->assertOk()
            ->assertSee('data-public-discovery-shell', false)
            ->assertSee('data-auth-modal-root', false)
            ->assertSee('data-auto-open="true"', false);
    }

    public function test_shell_client_remounts_route_assets_and_rejects_external_fragment_assets(): void
    {
        $source = file_get_contents(resource_path('js/design_1/app_includes/public_discovery_shell.js'));

        $this->assertStringContainsString('shell:before-mount', $source);
        $this->assertStringContainsString('shell:mounted', $source);
        $this->assertStringContainsString('url.origin !== window.location.origin', $source);
        $this->assertStringContainsString("resolved.pathname.startsWith('/build/assets/')", $source);
        $this->assertStringContainsString("url.pathname.startsWith('/assets/design_1/css/')", $source);
        $this->assertStringContainsString("url.pathname.startsWith('/assets/design_1/js/')", $source);
        $this->assertStringContainsString('data-shell-notifications-toggle', $source);
        $this->assertStringContainsString('data-shell-notifications-panel', $source);
        $this->assertStringContainsString('data-shell-search-input', $source);
        $this->assertStringContainsString('contextSearchUrl', $source);
        $this->assertStringContainsString('internalNewTab', $source);
        $this->assertStringContainsString('normalizeInternalTargets', $source);
        $this->assertStringContainsString('normalizeInternalTargets(document)', $source);
        $this->assertStringContainsString('focus: false', $source);
        $this->assertStringContainsString('shellLoader.hidden = !loading', $source);
        $this->assertStringNotContainsString("center.setAttribute('data-loading-label'", $source);

        $styles = file_get_contents(resource_path('sass/design_1/public/_discovery-shell.scss'));
        $this->assertStringContainsString('.public-discovery-loader__dots', $styles);
        $this->assertStringContainsString('prefers-reduced-motion: reduce', $styles);
        $this->assertStringNotContainsString('discoverySkeleton', $styles);
    }

    public function test_authenticated_shell_exposes_an_instant_notification_popup(): void
    {
        $user = User::query()->where('email', 'user@gmail.com')->firstOrFail();

        $this->withoutMiddleware(SessionValidity::class)->actingAs($user)->get('/projects')
            ->assertOk()
            ->assertSee('data-shell-notifications-toggle', false)
            ->assertSee('data-shell-notifications-panel', false)
            ->assertSee('aria-expanded="false"', false)
            ->assertSee('hidden', false);
    }
}
