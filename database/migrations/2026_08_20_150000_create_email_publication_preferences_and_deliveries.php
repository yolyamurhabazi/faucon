<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::table('research_records', function (Blueprint $table) {
            $table->string('cover_image', 500)->nullable()->after('external_url');
        });

        Schema::create('email_preferences', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id')->unique();
            $table->boolean('new_jobs')->default(true);
            $table->boolean('new_research')->default(true);
            $table->boolean('new_projects')->default(true);
            $table->boolean('new_startups')->default(true);
            $table->timestamps();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('publication_email_deliveries', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id')->nullable();
            $table->string('recipient_hash', 64);
            $table->string('publishable_type', 120);
            $table->unsignedBigInteger('publishable_id');
            $table->string('event_key', 80)->default('published');
            $table->enum('status', ['pending', 'sent', 'failed', 'skipped'])->default('pending');
            $table->unsignedTinyInteger('attempts')->default(0);
            $table->string('failure_code', 120)->nullable();
            $table->timestamp('sent_at')->nullable();
            $table->timestamps();

            $table->unique(
                ['recipient_hash', 'publishable_type', 'publishable_id', 'event_key'],
                'publication_email_delivery_unique'
            );
            $table->index(['publishable_type', 'publishable_id', 'status'], 'publication_email_content_status_idx');
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('publication_email_deliveries');
        Schema::dropIfExists('email_preferences');
        Schema::table('research_records', function (Blueprint $table) {
            $table->dropColumn('cover_image');
        });
    }
};
