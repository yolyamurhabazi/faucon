<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Str;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('professional_posts', function (Blueprint $table) {
            $table->string('language', 12)->default('en')->index();
            $table->string('lifecycle_status', 24)->default('published')->index();
            $table->boolean('comments_enabled')->default(true);
            $table->string('media_status', 24)->default('none')->index();
            $table->timestamp('published_at')->nullable()->index();
            $table->timestamp('scheduled_at')->nullable()->index();
            $table->timestamp('edited_at')->nullable();
            $table->timestamp('last_activity_at')->nullable()->index();
            $table->unsignedBigInteger('reactions_count')->default(0);
            $table->unsignedBigInteger('comments_count')->default(0);
            $table->unsignedBigInteger('views_count')->default(0);
            $table->unsignedBigInteger('shares_count')->default(0);
        });

        Schema::table('professional_post_media', function (Blueprint $table) {
            $table->uuid('public_id')->nullable()->unique();
            $table->string('disk', 40)->default('social');
            $table->string('path')->nullable();
            $table->string('original_name')->nullable();
            $table->string('mime_type', 120)->nullable();
            $table->string('checksum', 64)->nullable()->index();
            $table->unsignedBigInteger('size_bytes')->default(0);
            $table->unsignedInteger('duration_seconds')->nullable();
            $table->unsignedInteger('width')->nullable();
            $table->unsignedInteger('height')->nullable();
            $table->string('orientation', 20)->nullable();
            $table->string('poster_path')->nullable();
            $table->string('hls_path')->nullable();
            $table->json('variants')->nullable();
            $table->string('alt_text', 500)->nullable();
            $table->text('caption')->nullable();
            $table->string('subtitles_path')->nullable();
            $table->string('status', 24)->default('ready')->index();
            $table->text('processing_error')->nullable();
            $table->timestamps();
        });

        Schema::create('professional_hashtags', function (Blueprint $table) {
            $table->id(); $table->string('slug', 100)->unique(); $table->string('label', 100); $table->unsignedBigInteger('uses_count')->default(0); $table->timestamps();
        });
        Schema::create('professional_post_hashtags', function (Blueprint $table) {
            $table->unsignedBigInteger('post_id'); $table->unsignedBigInteger('hashtag_id');
            $table->primary(['post_id', 'hashtag_id']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('hashtag_id')->references('id')->on('professional_hashtags')->cascadeOnDelete();
        });
        Schema::create('professional_post_mentions', function (Blueprint $table) {
            $table->id(); $table->unsignedBigInteger('post_id'); $table->unsignedInteger('user_id'); $table->timestamps();
            $table->unique(['post_id', 'user_id']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });
        Schema::create('professional_poll_options', function (Blueprint $table) {
            $table->id(); $table->uuid('public_id')->unique(); $table->unsignedBigInteger('post_id'); $table->string('label', 500); $table->unsignedInteger('position')->default(0); $table->unsignedBigInteger('votes_count')->default(0); $table->timestamps();
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
        });
        Schema::create('professional_poll_votes', function (Blueprint $table) {
            $table->id(); $table->unsignedBigInteger('post_id'); $table->unsignedBigInteger('option_id'); $table->unsignedInteger('user_id'); $table->timestamps();
            $table->unique(['post_id', 'user_id']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('option_id')->references('id')->on('professional_poll_options')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });
        Schema::create('professional_post_shares', function (Blueprint $table) {
            $table->id(); $table->unsignedBigInteger('post_id'); $table->unsignedInteger('user_id'); $table->string('type', 24)->default('share'); $table->string('destination', 80)->nullable(); $table->timestamps();
            $table->unique(['post_id', 'user_id', 'type']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });
        Schema::create('professional_post_impressions', function (Blueprint $table) {
            $table->id(); $table->unsignedBigInteger('post_id'); $table->unsignedInteger('user_id')->nullable(); $table->string('visitor_hash', 64); $table->string('view_key', 64)->unique(); $table->string('source', 40)->default('feed'); $table->unsignedInteger('visible_ms')->default(0); $table->timestamp('created_at')->useCurrent();
            $table->index(['post_id', 'created_at']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
        });
        Schema::create('professional_video_views', function (Blueprint $table) {
            $table->id(); $table->uuid('session_id')->unique(); $table->unsignedBigInteger('post_id'); $table->unsignedBigInteger('media_id'); $table->unsignedInteger('user_id')->nullable(); $table->string('visitor_hash', 64); $table->string('source', 40)->default('feed');
            $table->unsignedInteger('watched_seconds')->default(0); $table->unsignedInteger('duration_seconds')->default(0); $table->unsignedTinyInteger('completion_percent')->default(0); $table->json('milestones')->nullable(); $table->timestamps();
            $table->index(['post_id', 'created_at']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('media_id')->references('id')->on('professional_post_media')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
        });
        Schema::create('professional_social_daily_aggregates', function (Blueprint $table) {
            $table->id(); $table->date('date'); $table->unsignedBigInteger('post_id')->nullable(); $table->unsignedInteger('author_id')->nullable();
            $table->unsignedBigInteger('impressions')->default(0); $table->unsignedBigInteger('unique_reach')->default(0); $table->unsignedBigInteger('video_views')->default(0); $table->unsignedBigInteger('watch_seconds')->default(0); $table->unsignedBigInteger('reactions')->default(0); $table->unsignedBigInteger('comments')->default(0); $table->unsignedBigInteger('shares')->default(0); $table->json('retention')->nullable(); $table->timestamps();
            $table->unique(['date', 'post_id']); $table->index(['author_id', 'date']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('author_id')->references('id')->on('users')->nullOnDelete();
        });
        Schema::create('professional_social_health_daily', function (Blueprint $table) {
            $table->id(); $table->date('date')->unique(); $table->unsignedBigInteger('ajax_errors')->default(0); $table->unsignedBigInteger('websocket_connections')->default(0); $table->unsignedBigInteger('websocket_errors')->default(0); $table->unsignedBigInteger('polling_fallbacks')->default(0); $table->timestamps();
        });
        Schema::create('professional_social_events', function (Blueprint $table) {
            $table->id(); $table->string('event_type', 80); $table->unsignedInteger('actor_id')->nullable(); $table->nullableMorphs('subject'); $table->string('visibility', 24)->default('public')->index(); $table->json('payload')->nullable(); $table->timestamp('created_at')->useCurrent();
            $table->index(['visibility', 'id']); $table->foreign('actor_id')->references('id')->on('users')->nullOnDelete();
        });
        Schema::create('professional_media_uploads', function (Blueprint $table) {
            $table->id(); $table->uuid('public_id')->unique(); $table->unsignedInteger('user_id'); $table->unsignedBigInteger('post_id')->nullable();
            $table->string('disk', 40); $table->string('path'); $table->string('upload_id')->nullable(); $table->string('original_name'); $table->string('mime_type', 120); $table->unsignedBigInteger('size_bytes');
            $table->unsignedInteger('part_size')->default(10485760); $table->unsignedInteger('total_parts')->default(1); $table->json('parts')->nullable(); $table->string('checksum', 64)->nullable(); $table->string('status', 24)->default('created')->index(); $table->timestamp('expires_at')->index(); $table->timestamps();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('post_id')->references('id')->on('professional_posts')->nullOnDelete();
        });
        Schema::create('professional_idempotency_keys', function (Blueprint $table) {
            $table->id(); $table->unsignedInteger('user_id'); $table->string('key', 100); $table->string('action', 120); $table->unsignedSmallInteger('status_code')->default(200); $table->json('response')->nullable(); $table->timestamps();
            $table->unique(['user_id', 'key', 'action']); $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        DB::table('professional_posts')->whereNull('published_at')->update(['published_at' => DB::raw('created_at'), 'last_activity_at' => DB::raw('created_at')]);
        DB::table('professional_post_media')->whereNull('public_id')->orderBy('id')->get(['id'])->each(function ($media) {
            DB::table('professional_post_media')->where('id', $media->id)->update(['public_id' => (string) Str::uuid(), 'disk' => 'social', 'path' => null, 'status' => 'ready', 'created_at' => now(), 'updated_at' => now()]);
        });
    }

    public function down(): void
    {
        foreach (['professional_idempotency_keys','professional_media_uploads','professional_social_events','professional_social_health_daily','professional_social_daily_aggregates','professional_video_views','professional_post_impressions','professional_post_shares','professional_poll_votes','professional_poll_options','professional_post_mentions','professional_post_hashtags','professional_hashtags'] as $table) Schema::dropIfExists($table);
        Schema::table('professional_post_media', function (Blueprint $table) {
            $table->dropColumn(['public_id','disk','path','original_name','mime_type','checksum','size_bytes','duration_seconds','width','height','orientation','poster_path','hls_path','variants','alt_text','caption','subtitles_path','status','processing_error','created_at','updated_at']);
        });
        Schema::table('professional_posts', function (Blueprint $table) {
            $table->dropColumn(['language','lifecycle_status','comments_enabled','media_status','published_at','scheduled_at','edited_at','last_activity_at','reactions_count','comments_count','views_count','shares_count']);
        });
    }
};
