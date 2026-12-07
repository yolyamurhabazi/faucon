<?php

namespace Tests\Feature;

use App\Http\Middleware\LicenseCheck;
use App\Http\Middleware\MobileAppLicenseCheck;
use App\Http\Middleware\PluginBundleLicenseCheck;
use App\Http\Middleware\ThemeBuilderLicenseCheck;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Route;
use Tests\TestCase;

class EducationalEditionTest extends TestCase
{
    public function test_commercial_activation_routes_are_not_registered(): void
    {
        $this->assertFalse(Route::has('purchase.code.show'));
        $this->assertFalse(Route::has('purchase.code.store'));
        $this->assertFalse(Route::has('admin.licenses'));
        $this->assertFalse(Route::has('admin.plugin.license'));
        $this->assertFalse(Route::has('admin.theme-builder.license'));
        $this->assertFalse(Route::has('admin.mobile_app.license'));

        $this->get('/purchase-code')->assertNotFound();
    }

    public function test_public_application_is_available_without_a_purchase_code(): void
    {
        $response = $this->get('/');

        $response->assertOk();
        $this->assertNotSame('', trim($response->getContent()));
        $response->assertSee('Learn');
        $response->assertSee('data-public-discovery-shell', false);
        $response->assertSee('react-home-feed-root', false);
        $response->assertSee('react-home-feed-data', false);
        $response->assertDontSee('href="/network"', false);
        $response->assertSee('/assets/design_1/css/app.min.css', false);
        $response->assertSee('/assets/brand/faucon-tech-mark.png', false);
        $response->assertDontSee('Campus LMS');
        $this->assertStringNotContainsString('/purchase-code', $response->headers->get('Location', ''));

        $this->get('/?react=0')
            ->assertOk()
            ->assertSee('data-social-network', false)
            ->assertSee('social-stories-shell', false);
    }

    public function test_legacy_license_middleware_names_are_non_blocking_compatibility_bridges(): void
    {
        $request = Request::create('/educational-edition-check', 'GET');
        $next = static fn () => response('available', 200);

        foreach ([
            LicenseCheck::class,
            PluginBundleLicenseCheck::class,
            ThemeBuilderLicenseCheck::class,
            MobileAppLicenseCheck::class,
        ] as $middleware) {
            $response = app($middleware)->handle($request, $next);

            $this->assertSame(200, $response->getStatusCode());
            $this->assertSame('available', $response->getContent());
        }
    }
}
