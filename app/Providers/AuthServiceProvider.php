<?php

namespace App\Providers;

use App\Models\Api\CourseForumAnswer;
use App\Models\Webinar;
use App\Models\CourseForum;
use App\Models\Section;
use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\ProfessionalConversation;
use App\Models\ResearchRecord;
use App\Models\ResearchFile;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalStory;
use App\Models\Startup;
use App\Models\ImpactGoal;
use App\Policies\CourseForumAnswerPolicy;
use App\Policies\CourseForumPolicy;
use App\Policies\WebinarPolicy;
use App\Policies\FreelanceContractPolicy;
use App\Policies\FreelanceMissionPolicy;
use App\Policies\ProfessionalConversationPolicy;
use App\Policies\ResearchRecordPolicy;
use App\Policies\ResearchFilePolicy;
use App\Policies\ProfessionalPostPolicy;
use App\Policies\ProfessionalProfilePolicy;
use App\Policies\ProfessionalProjectPolicy;
use App\Policies\ProfessionalStoryPolicy;
use App\Policies\StartupPolicy;
use App\Policies\ImpactGoalPolicy;
use Illuminate\Foundation\Support\Providers\AuthServiceProvider as ServiceProvider;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Schema;

class AuthServiceProvider extends ServiceProvider
{
    /**
     * The policy mappings for the application.
     *
     * @var array
     */
    protected $policies = [
        // 'App\Model' => 'App\Policies\ModelPolicy',
        CourseForum::class => CourseForumPolicy::class,
        CourseForumAnswer::class => CourseForumAnswerPolicy::class ,
        Webinar::class => WebinarPolicy::class
        ,ProfessionalProfile::class => ProfessionalProfilePolicy::class
        ,ProfessionalProject::class => ProfessionalProjectPolicy::class
        ,ProfessionalPost::class => ProfessionalPostPolicy::class
        ,ProfessionalStory::class => ProfessionalStoryPolicy::class
        ,FreelanceMission::class => FreelanceMissionPolicy::class
        ,FreelanceContract::class => FreelanceContractPolicy::class
        ,Startup::class => StartupPolicy::class
        ,ProfessionalConversation::class => ProfessionalConversationPolicy::class
        ,ResearchRecord::class => ResearchRecordPolicy::class
        ,ResearchFile::class => ResearchFilePolicy::class
        ,ImpactGoal::class => ImpactGoalPolicy::class
    ];

    /**
     * Register any authentication / authorization services.
     *
     * @return void
     */
    public function boot()
    {

        $this->registerPolicies();

        // Route discovery and caching are structural operations. They must not
        // depend on the legacy MySQL instance being online while the Next/Go
        // migration inventory is generated.
        $artisanCommand = $_SERVER['argv'][1] ?? '';
        $routeInventory = filter_var(env('LMS_ROUTE_INVENTORY', false), FILTER_VALIDATE_BOOL);
        if ($routeInventory || ($this->app->runningInConsole() && in_array($artisanCommand, ['route:list', 'route:cache', 'route:clear'], true))) {
            return;
        }

        // Artisan must be able to bootstrap against a fresh database so the
        // migrations can create the authorization tables in the first place.
        if (!Schema::hasTable('sections')) {
            return;
        }

        $minutes = 60 * 60; // 1 hour
        $sections = Cache::remember('sections', $minutes, function () {
            return Section::all();
        });

        $scopes = [];
        foreach ($sections as $section) {
            $scopes[$section->name] = $section->caption;
            Gate::define($section->name, function ($user) use ($section) {
                return $user->hasPermission($section->name);
            });
        }


        //
    }
}
