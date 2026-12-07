<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
use \Illuminate\Support\Facades\DB;

class EditDiscountsTable extends Migration
{
    /**
     * Run the migrations.
     *
     * @return void
     */
    public function up()
    {
        if (Schema::hasColumn('discounts', 'name')) {
            Schema::table('discounts', function (Blueprint $table) {
                $table->dropColumn('name');
            });
        }

        if (Schema::hasColumn('discount_users', 'count')) {
            Schema::table('discount_users', function (Blueprint $table) {
                $table->dropColumn('count');
            });
        }

        if (Schema::hasColumn('discounts', 'started_at')) {
            Schema::table('discounts', function (Blueprint $table) {
                $table->dropColumn('started_at');
            });
        }

        DB::statement("ALTER TABLE `discounts` MODIFY COLUMN `created_at` int UNSIGNED NOT NULL AFTER `expired_at`");

        Schema::table('discounts', function (Blueprint $table) {
            $table->string('title')->after('creator_id');
            $table->string('code', 64)->after('title')->unique();
            $table->enum('type', ['all_users', 'special_users'])->after('count');
        });
    }
}
