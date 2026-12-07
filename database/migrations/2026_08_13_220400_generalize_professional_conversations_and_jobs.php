<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('professional_conversations', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->enum('type', ['direct', 'group', 'context'])->default('direct');
            $table->nullableMorphs('context');
            $table->string('title')->nullable();
            $table->unsignedInteger('created_by');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('created_by')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_conversation_participants', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('conversation_id');
            $table->unsignedInteger('user_id');
            $table->enum('role', ['owner', 'member'])->default('member');
            $table->timestamp('last_read_at')->nullable();
            $table->timestamp('muted_until')->nullable();
            $table->timestamp('archived_at')->nullable();
            $table->timestamp('joined_at')->useCurrent();
            $table->unique(['conversation_id', 'user_id'], 'professional_conversation_participant_unique');
            $table->foreign('conversation_id')->references('id')->on('professional_conversations')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_messages', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('conversation_id');
            $table->unsignedInteger('sender_id')->nullable();
            $table->unsignedBigInteger('reply_to_id')->nullable();
            $table->enum('type', ['text', 'system', 'file'])->default('text');
            $table->longText('body');
            $table->json('metadata')->nullable();
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('conversation_id')->references('id')->on('professional_conversations')->cascadeOnDelete();
            $table->foreign('sender_id')->references('id')->on('users')->nullOnDelete();
            $table->foreign('reply_to_id')->references('id')->on('professional_messages')->nullOnDelete();
            $table->index(['conversation_id', 'created_at']);
        });

        Schema::create('professional_blocks', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('blocker_id');
            $table->unsignedInteger('blocked_id');
            $table->text('reason')->nullable();
            $table->timestamps();
            $table->unique(['blocker_id', 'blocked_id'], 'professional_block_unique');
            $table->foreign('blocker_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('blocked_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::table('jobs', function (Blueprint $table) {
            $table->unsignedBigInteger('startup_id')->nullable()->after('creator_id');
            $table->string('currency', 3)->nullable()->after('payment_period');
            $table->foreign('startup_id')->references('id')->on('startups')->nullOnDelete();
        });

        Schema::table('job_requests', function (Blueprint $table) {
            $table->enum('pipeline_status', ['received', 'shortlisted', 'interview', 'offer', 'accepted', 'rejected', 'withdrawn'])->default('received')->after('status');
            $table->text('private_notes')->nullable()->after('pipeline_status');
            $table->timestamp('updated_at')->nullable();
        });

        Schema::create('job_alerts', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->string('title');
            $table->json('filters');
            $table->enum('frequency', ['instant', 'daily', 'weekly'])->default('daily');
            $table->boolean('active')->default(true);
            $table->timestamps();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('job_pipeline_events', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('job_request_id');
            $table->unsignedInteger('actor_id')->nullable();
            $table->string('from_status')->nullable();
            $table->string('to_status');
            $table->text('note')->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->foreign('job_request_id')->references('id')->on('job_requests')->cascadeOnDelete();
            $table->foreign('actor_id')->references('id')->on('users')->nullOnDelete();
        });

        Schema::create('professional_audit_logs', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('actor_id')->nullable();
            $table->string('action');
            $table->nullableMorphs('auditable');
            $table->json('before')->nullable();
            $table->json('after')->nullable();
            $table->string('ip_hash', 64)->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->index(['action', 'created_at']);
            $table->foreign('actor_id')->references('id')->on('users')->nullOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_audit_logs');
        Schema::dropIfExists('job_pipeline_events');
        Schema::dropIfExists('job_alerts');
        Schema::table('job_requests', function (Blueprint $table) {
            $table->dropColumn(['pipeline_status', 'private_notes', 'updated_at']);
        });
        Schema::table('jobs', function (Blueprint $table) {
            $table->dropForeign(['startup_id']);
            $table->dropColumn(['startup_id', 'currency']);
        });
        Schema::dropIfExists('professional_blocks');
        Schema::dropIfExists('professional_messages');
        Schema::dropIfExists('professional_conversation_participants');
        Schema::dropIfExists('professional_conversations');
    }
};
