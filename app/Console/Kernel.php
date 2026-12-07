<?php

namespace App\Console;

use Illuminate\Console\Scheduling\Schedule;
use Illuminate\Foundation\Console\Kernel as ConsoleKernel;

class Kernel extends ConsoleKernel
{
    /**
     * The Artisan commands provided by your application.
     *
     * @var array
     */
    protected $commands = [
        //
    ];

    /**
     * Define the application's command schedule.
     *
     * @param  \Illuminate\Console\Scheduling\Schedule  $schedule
     * @return void
     */
    protected function schedule(Schedule $schedule)
    {
        $schedule->command('research:aggregate-metrics')->dailyAt('01:20')->withoutOverlapping();
        $schedule->command('research:scan-pending --limit=100')->everyFiveMinutes()->withoutOverlapping();
        $schedule->command('research:process-alerts')->hourly()->withoutOverlapping();
        $schedule->command('social:publish-scheduled')->everyMinute()->withoutOverlapping();
        $schedule->command('social:aggregate-metrics')->dailyAt('01:40')->withoutOverlapping();
        $schedule->command('social:prune-analytics')->dailyAt('02:10')->withoutOverlapping();
        $schedule->call(fn () => \Illuminate\Support\Facades\DB::table('professional_idempotency_keys')->where('created_at', '<', now()->subDay())->delete())
            ->dailyAt('02:20')->name('social-prune-idempotency')->withoutOverlapping();
        $schedule->command('social:repair-counters')->weeklyOn(1, '03:00')->withoutOverlapping();
    }

    /**
     * Register the commands for the application.
     *
     * @return void
     */
    protected function commands()
    {
        $this->load(__DIR__.'/Commands');

        require base_path('routes/console.php');
    }
}
