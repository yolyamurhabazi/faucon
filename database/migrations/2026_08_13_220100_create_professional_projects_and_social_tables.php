<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('professional_projects', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('owner_id');
            $table->nullableMorphs('projectable');
            $table->string('slug')->unique();
            $table->string('title');
            $table->text('summary')->nullable();
            $table->longText('description')->nullable();
            $table->string('cover_image')->nullable();
            $table->string('demo_url')->nullable();
            $table->string('repository_url')->nullable();
            $table->enum('visibility', ['public', 'connections', 'members', 'private'])->default('public');
            $table->enum('status', ['draft', 'published', 'archived'])->default('draft');
            $table->boolean('looking_for_collaborators')->default(false);
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('owner_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('project_members', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('project_id');
            $table->unsignedInteger('user_id');
            $table->string('role')->default('member');
            $table->enum('status', ['invited', 'active', 'declined'])->default('invited');
            $table->timestamps();
            $table->unique(['project_id', 'user_id'], 'project_member_unique');
            $table->foreign('project_id')->references('id')->on('professional_projects')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('project_media', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('project_id');
            $table->enum('type', ['image', 'video', 'document', 'link'])->default('image');
            $table->string('url');
            $table->string('title')->nullable();
            $table->unsignedInteger('order')->default(0);
            $table->timestamps();
            $table->foreign('project_id')->references('id')->on('professional_projects')->cascadeOnDelete();
        });

        Schema::create('professional_posts', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('author_id');
            $table->nullableMorphs('publisher');
            $table->unsignedBigInteger('repost_of_id')->nullable();
            $table->longText('body')->nullable();
            $table->enum('post_type', ['post', 'link', 'poll', 'project_update'])->default('post');
            $table->enum('visibility', ['public', 'connections', 'members', 'private'])->default('public');
            $table->json('metadata')->nullable();
            $table->enum('status', ['published', 'pending', 'hidden'])->default('published');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('author_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('repost_of_id')->references('id')->on('professional_posts')->nullOnDelete();
        });

        Schema::create('professional_post_media', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('post_id');
            $table->enum('type', ['image', 'video', 'document', 'link']);
            $table->string('url');
            $table->string('title')->nullable();
            $table->unsignedInteger('order')->default(0);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
        });

        Schema::create('professional_reactions', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->morphs('reactable');
            $table->enum('type', ['like', 'celebrate', 'support', 'insightful'])->default('like');
            $table->timestamps();
            $table->unique(['user_id', 'reactable_type', 'reactable_id'], 'professional_reaction_unique');
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_comments', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->morphs('commentable');
            $table->unsignedBigInteger('parent_id')->nullable();
            $table->text('body');
            $table->enum('status', ['published', 'pending', 'hidden'])->default('published');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('parent_id')->references('id')->on('professional_comments')->cascadeOnDelete();
        });

        Schema::create('professional_bookmarks', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->morphs('bookmarkable');
            $table->timestamps();
            $table->unique(['user_id', 'bookmarkable_type', 'bookmarkable_id'], 'professional_bookmark_unique');
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_bookmarks');
        Schema::dropIfExists('professional_comments');
        Schema::dropIfExists('professional_reactions');
        Schema::dropIfExists('professional_post_media');
        Schema::dropIfExists('professional_posts');
        Schema::dropIfExists('project_media');
        Schema::dropIfExists('project_members');
        Schema::dropIfExists('professional_projects');
    }
};
