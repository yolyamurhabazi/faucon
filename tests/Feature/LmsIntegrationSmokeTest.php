<?php

namespace Tests\Feature;

use App\Mixins\BulkImports\ImportManager;
use App\Models\Permission;
use App\Models\Theme;
use App\Models\Webinar;
use App\User;
use App\Http\Middleware\SessionValidity;
use Illuminate\Support\Facades\Schema;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use League\Csv\Reader;
use Tests\TestCase;

class LmsIntegrationSmokeTest extends TestCase
{
    public function test_public_course_catalog_renders_with_empty_financial_values(): void
    {
        $this->get('/classes')
            ->assertOk()
            ->assertSee('Python Foundations');
    }

    public function test_application_restores_a_persistent_pure_black_dark_theme(): void
    {
        $theme = Theme::query()->where('enable', true)->with('color')->firstOrFail();
        $palettes = json_decode($theme->color->content, true);

        $this->assertSame('#F5F8F9', $palettes['light']['gray']);
        $this->assertSame('#000000', getThemeColorsMode()['dark']['gray']);
        $this->assertSame('light', getUserThemeColorMode());

        $this->withCookie('user_theme_color_mode', 'dark')
            ->get('/research')
            ->assertOk()
            ->assertSee('dark-mode public-discovery-shell-active', false)
            ->assertSee('js-theme-color-toggle', false)
            ->assertSee('data-shell-right-toggle', false)
            ->assertSee('--body-bg:#000000', false);

        $this->postJson('/set-theme-color-mode', ['mode' => 'dark'])
            ->assertOk()
            ->assertJsonPath('mode', 'dark')
            ->assertCookie('user_theme_color_mode', 'dark');

        $this->postJson('/set-theme-color-mode', ['mode' => 'unsupported'])
            ->assertUnprocessable();
    }

    public function test_shared_catalog_navigation_stays_dark_across_public_modules(): void
    {
        foreach (['/classes', '/research', '/projects', '/startups', '/freelancers', '/portfolios', '/forums/search'] as $url) {
            $this->withCookie('user_theme_color_mode', 'dark')
                ->get($url)
                ->assertOk()
                ->assertSee('dark-mode public-discovery-shell-active', false)
                ->assertSee('public-catalog-search', false);
        }

        $styles = file_get_contents(resource_path('sass/design_1/public/_discovery-shell.scss'));
        $this->assertStringContainsString('.dark-mode .public-catalog-search {', $styles);
        $this->assertStringContainsString('.dark-mode .public-catalog-search__field .form-control {', $styles);
        $this->assertStringContainsString('.dark-mode .public-catalog-search__count strong { color: #F5F5F5; }', $styles);
    }

    public function test_professional_publications_are_fused_into_home_without_a_network_navigation_item(): void
    {
        $this->assertTrue((bool) getFeaturesSettings('professional_network'));
        $this->assertTrue((bool) getFeaturesSettings('social_feed_v2'));

        $this->get('/network')
            ->assertRedirect('/')
            ->assertDontSee('data-social-network', false);
        $this->get('/')
            ->assertOk()
            ->assertSee('react-home-feed-root', false)
            ->assertSee('react-home-feed-data', false)
            ->assertDontSee('href="/network"', false);
        $this->get('/?react=0')
            ->assertOk()
            ->assertSee('data-social-network', false)
            ->assertSee('social-stories-shell', false);
    }

    public function test_learner_has_access_to_seeded_learning_routes(): void
    {
        $this->withoutMiddleware(SessionValidity::class);

        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $course = Webinar::query()->where('slug', 'python-foundations-demo')->firstOrFail();

        $this->assertTrue($course->checkUserHasBought($learner));
        $this->assertTrue(Permission::query()
            ->where('role_id', $learner->role_id)
            ->where('allow', true)
            ->whereHas('sections', fn ($query) => $query->where('name', 'panel_webinars_learning_page'))
            ->exists());

        $this->actingAs($learner)->followingRedirects()->get('/panel/courses/purchases')->assertOk()->assertSee('My purchases');
        $this->actingAs($learner)->followingRedirects()->get('/course/learning/python-foundations-demo')->assertOk()->assertSee('Your First Python Program');
        $this->actingAs($learner)->followingRedirects()->get('/panel/assignments/my-requests')->assertOk()->assertSee('Build a Personal Learning Tracker');
        $this->actingAs($learner)->followingRedirects()->get('/panel/quizzes/opens')->assertOk()->assertSee('My Results');
        $this->actingAs($learner)->followingRedirects()->get('/panel/quizzes/1/overview')->assertOk()->assertSee('Python Foundations Check');
        $this->actingAs($learner)->followingRedirects()->get('/panel/events-calender')->assertOk()->assertSee('Events Calendar');
    }

    public function test_discount_schema_matches_the_queries_used_by_course_pages(): void
    {
        $this->assertTrue(Schema::hasColumn('discounts', 'status'));
    }

    public function test_seeded_quiz_contains_one_correct_answer_and_two_distractors(): void
    {
        $quizId = DB::table('quiz_translations')
            ->where('title', 'Python Foundations Check')
            ->value('quiz_id');
        $questionId = DB::table('quizzes_questions')->where('quiz_id', $quizId)->value('id');
        $answers = DB::table('quizzes_questions_answers')->where('question_id', $questionId)->get();

        $this->assertCount(3, $answers);
        $this->assertSame(1, $answers->where('correct', 1)->count());
        $this->assertSame(2, $answers->where('correct', 0)->count());
    }

    public function test_all_csv_samples_contain_one_valid_example_record(): void
    {
        foreach (['courses', 'categories', 'users', 'products'] as $type) {
            $reader = Reader::createFromPath(public_path("vendor/imports-csv-sample-files/{$type}.csv"), 'r');
            $reader->setHeaderOffset(0);
            $records = iterator_to_array($reader->getRecords());

            $this->assertCount(1, $records, "The {$type} sample must contain one example row.");

            $validator = validator(reset($records), ImportManager::makeChannel($type)->getValidatorRule());
            $this->assertFalse($validator->fails(), "The {$type} sample is invalid: {$validator->errors()->toJson()}");
        }
    }

    public function test_admin_csv_validation_screen_accepts_every_sample(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $admin = User::query()->where('email', 'admin@gmail.com')->firstOrFail();

        foreach (['courses', 'categories', 'users', 'products'] as $type) {
            $path = public_path("vendor/imports-csv-sample-files/{$type}.csv");
            $payload = [
                'type' => $type,
                'csv_file' => new UploadedFile($path, "{$type}.csv", 'text/csv', null, true),
            ];

            if ($type !== 'users') {
                $payload['locale'] = 'en';
            }

            if (in_array($type, ['courses', 'products'], true)) {
                $payload['currency'] = 'USD';
            }

            $this->actingAs($admin)
                ->post('/admin/imports/validation', $payload)
                ->assertOk()
                ->assertViewHas('validatedItems', fn (array $items) => count($items) === 1)
                ->assertViewHas('errorsItems', []);
        }
    }
}
