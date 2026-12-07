<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('professional_profiles', function (Blueprint $table) {
            $table->index(['is_public', 'availability'], 'professional_profiles_public_availability_idx');
            $table->index(['is_public', 'preferred_work_arrangement'], 'professional_profiles_public_work_idx');
        });
        Schema::table('professional_projects', function (Blueprint $table) {
            $table->index(['status', 'visibility', 'created_at'], 'professional_projects_directory_idx');
        });
        Schema::table('startups', function (Blueprint $table) {
            $table->index(['status', 'stage'], 'startups_status_stage_idx');
            $table->index(['status', 'country'], 'startups_status_country_idx');
        });
        Schema::table('freelance_services', function (Blueprint $table) {
            $table->index(['status', 'freelancer_id'], 'freelance_services_directory_idx');
        });
        Schema::table('freelance_missions', function (Blueprint $table) {
            $table->index(['status', 'visibility'], 'freelance_missions_directory_idx');
        });
        Schema::table('user_skills', function (Blueprint $table) {
            $table->index(['skill_id', 'is_visible'], 'user_skills_directory_idx');
        });
    }

    public function down(): void
    {
        Schema::table('user_skills', fn (Blueprint $table) => $table->dropIndex('user_skills_directory_idx'));
        Schema::table('freelance_missions', fn (Blueprint $table) => $table->dropIndex('freelance_missions_directory_idx'));
        Schema::table('freelance_services', fn (Blueprint $table) => $table->dropIndex('freelance_services_directory_idx'));
        Schema::table('startups', function (Blueprint $table) {
            $table->dropIndex('startups_status_stage_idx');
            $table->dropIndex('startups_status_country_idx');
        });
        Schema::table('professional_projects', fn (Blueprint $table) => $table->dropIndex('professional_projects_directory_idx'));
        Schema::table('professional_profiles', function (Blueprint $table) {
            $table->dropIndex('professional_profiles_public_availability_idx');
            $table->dropIndex('professional_profiles_public_work_idx');
        });
    }
};
