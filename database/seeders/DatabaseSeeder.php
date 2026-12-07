<?php
namespace Database\Seeders;

use Illuminate\Database\Seeder;

class DatabaseSeeder extends Seeder
{
    /**
     * Seed the application's database.
     *
     * @return void
     */
    public function run()
    {
        $this->call(RolesTableSeeder::class);

        $this->call(SectionsTableSeeder::class);

        $this->call(AdminPermissionsTableSeeder::class);

        $this->call(LearnerRolePermissionsSeeder::class);

        $this->call(UsersTableSeeder::class);

        $this->call(PaymentChannelsTableSeeder::class);

        $this->call(InitialSettingsSeeder::class);

        $this->call(LandingBuilderComponentsSeeder::class);

        $this->call(ThemeHeaderFooterSeeder::class);

        $this->call(DefaultThemeSeeder::class);

        $this->call(NativeLmsThemeSeeder::class);
        $this->call(ProfessionalEcosystemSeeder::class);
        $this->call(ResearchRepositorySeeder::class);
        $this->call(LearnerDemoDataSeeder::class);
        $this->call(ProfessionalDemoDataSeeder::class);
        $this->call(MessagingStoreDemoSeeder::class);
    }
}
