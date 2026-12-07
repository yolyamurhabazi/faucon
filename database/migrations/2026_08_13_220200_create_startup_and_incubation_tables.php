<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('startups', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('owner_id');
            $table->string('slug')->unique();
            $table->string('name');
            $table->string('tagline')->nullable();
            $table->longText('pitch')->nullable();
            $table->string('sector')->nullable();
            $table->enum('stage', ['idea', 'prototype', 'mvp', 'early', 'growth', 'scale'])->default('idea');
            $table->string('country', 2)->nullable();
            $table->string('website')->nullable();
            $table->string('logo')->nullable();
            $table->string('cover_image')->nullable();
            $table->string('pitch_deck')->nullable();
            $table->enum('pitch_visibility', ['public', 'members', 'private'])->default('private');
            $table->json('traction')->nullable();
            $table->enum('status', ['draft', 'published', 'pending', 'suspended'])->default('draft');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('owner_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('startup_members', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('startup_id');
            $table->unsignedInteger('user_id');
            $table->enum('role', ['owner', 'admin', 'editor', 'recruiter', 'finance', 'member'])->default('member');
            $table->string('title')->nullable();
            $table->enum('status', ['invited', 'active', 'declined'])->default('invited');
            $table->timestamps();
            $table->unique(['startup_id', 'user_id'], 'startup_member_unique');
            $table->foreign('startup_id')->references('id')->on('startups')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('startup_milestones', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('startup_id');
            $table->string('title');
            $table->text('description')->nullable();
            $table->date('target_date')->nullable();
            $table->date('completed_at')->nullable();
            $table->enum('status', ['planned', 'in_progress', 'completed', 'blocked'])->default('planned');
            $table->timestamps();
            $table->foreign('startup_id')->references('id')->on('startups')->cascadeOnDelete();
        });

        Schema::create('incubation_programs', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('organization_id');
            $table->string('slug')->unique();
            $table->string('title');
            $table->longText('description')->nullable();
            $table->date('applications_open_at')->nullable();
            $table->date('applications_close_at')->nullable();
            $table->date('starts_at')->nullable();
            $table->date('ends_at')->nullable();
            $table->unsignedInteger('capacity')->nullable();
            $table->enum('status', ['draft', 'open', 'active', 'completed'])->default('draft');
            $table->timestamps();
            $table->foreign('organization_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('incubation_applications', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('program_id');
            $table->unsignedBigInteger('startup_id');
            $table->text('motivation')->nullable();
            $table->enum('status', ['submitted', 'shortlisted', 'accepted', 'rejected', 'withdrawn'])->default('submitted');
            $table->timestamps();
            $table->unique(['program_id', 'startup_id'], 'incubation_application_unique');
            $table->foreign('program_id')->references('id')->on('incubation_programs')->cascadeOnDelete();
            $table->foreign('startup_id')->references('id')->on('startups')->cascadeOnDelete();
        });

        Schema::create('mentorship_sessions', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('program_id')->nullable();
            $table->unsignedBigInteger('startup_id');
            $table->unsignedInteger('mentor_id');
            $table->unsignedInteger('created_by');
            $table->dateTime('scheduled_at');
            $table->unsignedInteger('duration')->default(60);
            $table->string('meeting_link')->nullable();
            $table->text('agenda')->nullable();
            $table->text('notes')->nullable();
            $table->enum('status', ['scheduled', 'completed', 'canceled'])->default('scheduled');
            $table->timestamps();
            $table->foreign('program_id')->references('id')->on('incubation_programs')->nullOnDelete();
            $table->foreign('startup_id')->references('id')->on('startups')->cascadeOnDelete();
            $table->foreign('mentor_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('created_by')->references('id')->on('users')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('mentorship_sessions');
        Schema::dropIfExists('incubation_applications');
        Schema::dropIfExists('incubation_programs');
        Schema::dropIfExists('startup_milestones');
        Schema::dropIfExists('startup_members');
        Schema::dropIfExists('startups');
    }
};
