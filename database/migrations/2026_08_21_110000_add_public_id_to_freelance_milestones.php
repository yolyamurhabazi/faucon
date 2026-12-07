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
        Schema::table('freelance_milestones', function (Blueprint $table): void {
            $table->uuid('public_id')->nullable()->unique()->after('id');
        });
        DB::table('freelance_milestones')->whereNull('public_id')->orderBy('id')->each(fn ($row) =>
            DB::table('freelance_milestones')->where('id', $row->id)->update(['public_id' => (string) Str::uuid()])
        );
    }

    public function down(): void
    {
        Schema::table('freelance_milestones', fn (Blueprint $table) => $table->dropColumn('public_id'));
    }
};
