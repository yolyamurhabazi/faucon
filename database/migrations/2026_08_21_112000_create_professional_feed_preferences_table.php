<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('professional_feed_preferences', function (Blueprint $table) {
            $table->id();
            // This project still uses an unsigned INT for users.id. Using
            // foreignId() here would create an unsigned BIGINT and make fresh
            // installations fail while Laravel adds the foreign key.
            $table->unsignedInteger('user_id');
            $table->foreignId('post_id')->constrained('professional_posts')->cascadeOnDelete();
            $table->string('preference', 32);
            $table->timestamps();
            $table->unique(['user_id', 'post_id']);
            $table->index(['user_id', 'preference']);
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_feed_preferences');
    }
};
