<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('professional_stories', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('author_id');
            $table->text('caption')->nullable();
            $table->string('media_type', 20);
            $table->string('disk', 40)->default('social');
            $table->string('path', 1000);
            $table->string('mime_type', 120);
            $table->unsignedBigInteger('size_bytes')->default(0);
            $table->string('visibility', 30)->default('public');
            $table->string('status', 30)->default('published');
            $table->unsignedBigInteger('views_count')->default(0);
            $table->timestamp('expires_at');
            $table->timestamps();
            $table->softDeletes();
            $table->index(['status', 'expires_at']);
            $table->index(['author_id', 'expires_at']);
            $table->index(['visibility', 'expires_at']);
            $table->foreign('author_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_story_views', function (Blueprint $table) {
            $table->id();
            $table->foreignId('story_id')->constrained('professional_stories')->cascadeOnDelete();
            $table->unsignedInteger('user_id')->nullable();
            $table->string('visitor_hash', 64);
            $table->timestamp('viewed_at');
            $table->unique(['story_id', 'visitor_hash']);
            $table->index(['story_id', 'viewed_at']);
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_story_views');
        Schema::dropIfExists('professional_stories');
    }
};
