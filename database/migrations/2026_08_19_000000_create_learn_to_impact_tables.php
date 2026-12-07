<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('impact_goals', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('user_id');
            $table->enum('goal_type', ['career_job', 'freelance', 'promotion', 'entrepreneurship', 'research', 'career_change', 'other']);
            $table->string('title', 180);
            $table->text('description')->nullable();
            $table->string('target_role', 180)->nullable();
            $table->char('target_country', 2)->nullable();
            $table->enum('work_arrangement', ['any', 'on_site', 'remote', 'hybrid'])->default('any');
            $table->string('preferred_language', 12)->default('fr');
            $table->enum('strategy', ['fastest', 'affordable', 'flexible', 'local_opportunity', 'remote'])->default('fastest');
            $table->unsignedTinyInteger('weekly_hours')->default(5);
            $table->unsignedBigInteger('budget_minor')->nullable();
            $table->string('currency', 3)->default('USD');
            $table->date('target_date')->nullable();
            $table->enum('status', ['draft', 'active', 'paused', 'achieved', 'abandoned'])->default('active');
            $table->unsignedTinyInteger('progress')->default(0);
            $table->json('constraints')->nullable();
            $table->boolean('insights_enabled')->default(true);
            $table->timestamp('achieved_at')->nullable();
            $table->timestamps();
            $table->index(['user_id', 'status']);
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('impact_goal_skills', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('goal_id');
            $table->unsignedBigInteger('skill_id');
            $table->enum('importance', ['required', 'preferred'])->default('required');
            $table->unsignedTinyInteger('target_level')->default(2);
            $table->enum('source', ['manual', 'recommended'])->default('manual');
            $table->timestamps();
            $table->unique(['goal_id', 'skill_id']);
            $table->foreign('goal_id')->references('id')->on('impact_goals')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });

        Schema::create('impact_paths', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('goal_id');
            $table->enum('strategy', ['fastest', 'affordable', 'flexible', 'local_opportunity', 'remote']);
            $table->unsignedInteger('version')->default(1);
            $table->enum('status', ['active', 'superseded', 'completed'])->default('active');
            $table->text('summary')->nullable();
            $table->unsignedInteger('estimated_hours')->default(0);
            $table->unsignedBigInteger('estimated_cost_minor')->default(0);
            $table->string('currency', 3)->default('USD');
            $table->json('explanation')->nullable();
            $table->timestamp('generated_at')->useCurrent();
            $table->timestamps();
            $table->unique(['goal_id', 'version']);
            $table->index(['goal_id', 'status']);
            $table->foreign('goal_id')->references('id')->on('impact_goals')->cascadeOnDelete();
        });

        Schema::create('impact_path_steps', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('path_id');
            $table->unsignedInteger('position');
            $table->enum('step_type', ['course', 'skill', 'evidence', 'project', 'job', 'freelance', 'startup', 'research', 'simulation', 'challenge', 'custom']);
            $table->nullableMorphs('related');
            $table->string('title', 255);
            $table->text('description')->nullable();
            $table->enum('status', ['pending', 'in_progress', 'completed', 'skipped'])->default('pending');
            $table->boolean('is_required')->default(true);
            $table->unsignedInteger('estimated_hours')->default(0);
            $table->unsignedBigInteger('estimated_cost_minor')->default(0);
            $table->date('due_at')->nullable();
            $table->unsignedBigInteger('completion_evidence_id')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamp('completed_at')->nullable();
            $table->timestamps();
            $table->unique(['path_id', 'position']);
            $table->index(['path_id', 'status']);
            $table->foreign('path_id')->references('id')->on('impact_paths')->cascadeOnDelete();
            $table->foreign('completion_evidence_id')->references('id')->on('skill_evidences')->nullOnDelete();
        });

        Schema::create('professional_outcomes', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('user_id');
            $table->unsignedBigInteger('goal_id')->nullable();
            $table->enum('outcome_type', ['skill_demonstrated', 'project_completed', 'credential_earned', 'interview', 'mission_signed', 'employment', 'promotion', 'research_published', 'startup_launched', 'startup_milestone', 'other']);
            $table->string('title', 255);
            $table->text('description')->nullable();
            $table->nullableMorphs('source');
            $table->enum('verification_status', ['declared', 'pending', 'verified', 'rejected'])->default('declared');
            $table->unsignedInteger('verifier_id')->nullable();
            $table->date('occurred_at');
            $table->timestamp('verified_at')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamps();
            $table->index(['user_id', 'verification_status']);
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('goal_id')->references('id')->on('impact_goals')->nullOnDelete();
            $table->foreign('verifier_id')->references('id')->on('users')->nullOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_outcomes');
        Schema::dropIfExists('impact_path_steps');
        Schema::dropIfExists('impact_paths');
        Schema::dropIfExists('impact_goal_skills');
        Schema::dropIfExists('impact_goals');
    }
};
