<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('professional_reports', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('reporter_id');
            $table->nullableMorphs('reportable');
            $table->string('reason');
            $table->text('details')->nullable();
            $table->unsignedTinyInteger('risk_score')->default(0);
            $table->enum('status', ['open', 'reviewing', 'resolved', 'dismissed', 'appealed'])->default('open');
            $table->unsignedInteger('moderator_id')->nullable();
            $table->text('resolution')->nullable();
            $table->timestamps();
            $table->index(['status', 'risk_score', 'created_at']);
            $table->foreign('reporter_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('moderator_id')->references('id')->on('users')->nullOnDelete();
        });

        Schema::create('professional_verifications', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->enum('type', ['contact', 'identity', 'organization', 'payment', 'skill']);
            $table->enum('status', ['pending', 'verified', 'rejected', 'expired'])->default('pending');
            $table->nullableMorphs('subject');
            $table->string('provider')->nullable();
            $table->string('reference')->nullable();
            $table->timestamp('verified_at')->nullable();
            $table->timestamp('expires_at')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamps();
            $table->index(['user_id', 'type', 'status']);
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_moderation_actions', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('report_id')->nullable();
            $table->unsignedInteger('moderator_id');
            $table->nullableMorphs('target');
            $table->enum('action', ['approve', 'hide', 'limit', 'warn', 'suspend', 'restore', 'dismiss']);
            $table->text('reason');
            $table->timestamp('expires_at')->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->foreign('report_id')->references('id')->on('professional_reports')->nullOnDelete();
            $table->foreign('moderator_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('job_recruiters', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('job_id');
            $table->unsignedInteger('user_id');
            $table->enum('role', ['owner', 'recruiter', 'viewer'])->default('recruiter');
            $table->timestamps();
            $table->unique(['job_id', 'user_id']);
            $table->foreign('job_id')->references('id')->on('jobs')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('job_interviews', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('job_request_id');
            $table->unsignedInteger('created_by');
            $table->dateTime('scheduled_at');
            $table->unsignedInteger('duration')->default(60);
            $table->enum('mode', ['video', 'phone', 'on_site'])->default('video');
            $table->string('location_or_link')->nullable();
            $table->text('candidate_note')->nullable();
            $table->text('private_note')->nullable();
            $table->enum('status', ['scheduled', 'completed', 'canceled', 'no_show'])->default('scheduled');
            $table->timestamps();
            $table->foreign('job_request_id')->references('id')->on('job_requests')->cascadeOnDelete();
            $table->foreign('created_by')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('payment_provider_coverages', function (Blueprint $table) {
            $table->id();
            $table->string('provider');
            $table->string('country', 2)->nullable();
            $table->string('currency', 3);
            $table->enum('method', ['card', 'wallet', 'mobile_money', 'bank_transfer', 'offline']);
            $table->boolean('marketplace_capable')->default(false);
            $table->boolean('active')->default(false);
            $table->unsignedInteger('priority')->default(100);
            $table->json('limits')->nullable();
            $table->timestamps();
            $table->unique(['provider', 'country', 'currency', 'method'], 'payment_coverage_unique');
        });

        Schema::create('payment_webhook_events', function (Blueprint $table) {
            $table->id();
            $table->string('provider');
            $table->string('event_id');
            $table->string('event_type')->nullable();
            $table->string('payload_hash', 64);
            $table->enum('status', ['received', 'processed', 'ignored', 'failed'])->default('received');
            $table->text('error')->nullable();
            $table->timestamp('received_at')->useCurrent();
            $table->timestamp('processed_at')->nullable();
            $table->unique(['provider', 'event_id']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('payment_webhook_events');
        Schema::dropIfExists('payment_provider_coverages');
        Schema::dropIfExists('job_interviews');
        Schema::dropIfExists('job_recruiters');
        Schema::dropIfExists('professional_moderation_actions');
        Schema::dropIfExists('professional_verifications');
        Schema::dropIfExists('professional_reports');
    }
};
