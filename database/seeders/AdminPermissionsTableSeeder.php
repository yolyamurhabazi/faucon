<?php

namespace Database\Seeders;

use App\Models\Permission;
use App\Models\Section;
use Illuminate\Database\Seeder;

class AdminPermissionsTableSeeder extends Seeder
{
    public function run(): void
    {
        Section::query()->pluck('id')->each(function ($sectionId) {
            Permission::updateOrCreate(
                ['role_id' => 2, 'section_id' => $sectionId],
                ['allow' => true]
            );
        });
    }
}
