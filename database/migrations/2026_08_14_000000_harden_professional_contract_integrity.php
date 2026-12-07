<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('freelance_contracts', function (Blueprint $table) {
            $table->unique('mission_id', 'freelance_contract_mission_unique');
        });
    }

    public function down(): void
    {
        Schema::table('freelance_contracts', function (Blueprint $table) {
            $table->dropUnique('freelance_contract_mission_unique');
        });
    }
};
