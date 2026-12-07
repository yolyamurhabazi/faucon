<?php

namespace Database\Seeders;

use App\Models\Permission;
use App\Models\Role;
use App\Models\Section;
use Illuminate\Database\Seeder;

class LearnerRolePermissionsSeeder extends Seeder
{
    public function run(): void
    {
        $role = Role::query()->where('name', Role::$user)->first();

        if (empty($role)) {
            return;
        }

        $sectionNames = [
            // Learning
            'panel_webinars',
            'panel_webinars_learning_page',
            'panel_webinars_my_purchases',
            'panel_webinars_comments',
            'panel_webinars_favorites',
            'panel_webinars_personal_course_notes',
            'panel_upcoming_courses',
            'panel_upcoming_courses_followings',
            'panel_attendances',
            'panel_attendances_lists',

            // Evaluation
            'panel_assignments',
            'panel_assignments_lists',
            'panel_quizzes',
            'panel_quizzes_my_results',
            'panel_quizzes_not_participated',
            'panel_certificates',
            'panel_certificates_achievements',

            // Services available to a learner
            'panel_meetings',
            'panel_meetings_my_reservation',
            'panel_products',
            'panel_products_purchases',
            'panel_products_my_comments',
            'panel_financial',
            'panel_financial_summary',
            'panel_financial_payout',
            'panel_financial_charge_account',
            'panel_financial_subscribes',
            'panel_financial_installments',
            'panel_support',
            'panel_support_create',
            'panel_support_tickets',
            'panel_rewards',
            'panel_rewards_lists',

            // Community and optional modules
            'panel_forums',
            'panel_forums_new_topic',
            'panel_forums_my_topics',
            'panel_forums_my_posts',
            'panel_forums_bookmarks',
            'panel_events',
            'panel_events_my_purchases',
            'panel_events_my_comments',
            'panel_jobs',
            'panel_jobs_my_requests',
            'panel_jobs_my_comments',
            'panel_jobs_my_bookmarks',

            // Account
            'panel_notifications',
            'panel_notifications_lists',
            'panel_others',
            'panel_others_profile_setting',
            'panel_others_logout',
        ];

        $sectionIds = Section::query()
            ->whereIn('name', $sectionNames)
            ->pluck('id', 'name');

        foreach ($sectionNames as $sectionName) {
            $sectionId = $sectionIds->get($sectionName);

            if (!empty($sectionId)) {
                Permission::query()->updateOrCreate([
                    'role_id' => $role->id,
                    'section_id' => $sectionId,
                ], [
                    'allow' => true,
                ]);
            }
        }
    }
}
