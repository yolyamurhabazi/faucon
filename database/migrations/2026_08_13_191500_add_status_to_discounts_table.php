<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        if (!Schema::hasColumn('discounts', 'status')) {
            Schema::table('discounts', function (Blueprint $table) {
                $table->enum('status', ['active', 'inactive'])
                    ->default('active')
                    ->after('expired_at');
            });
        }
    }

    public function down(): void
    {
        if (Schema::hasColumn('discounts', 'status')) {
            Schema::table('discounts', function (Blueprint $table) {
                $table->dropColumn('status');
            });
        }
    }
};
