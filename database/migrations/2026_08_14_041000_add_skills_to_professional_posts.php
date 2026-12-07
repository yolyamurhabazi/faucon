<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('professional_post_skills', function (Blueprint $table) {
            $table->unsignedBigInteger('post_id');
            $table->unsignedBigInteger('skill_id');
            $table->timestamp('created_at')->nullable();
            $table->primary(['post_id', 'skill_id']);
            $table->index(['skill_id', 'post_id']);
            $table->foreign('post_id')->references('id')->on('professional_posts')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_post_skills');
    }
};
