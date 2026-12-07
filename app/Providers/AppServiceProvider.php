<?php

namespace App\Providers;

use App\Models\Job;
use App\Models\Accounting;
use App\Models\Order;
use App\Models\OrderItem;
use App\Models\ProfessionalProject;
use App\Models\ResearchRecord;
use App\Models\Sale;
use App\Models\Startup;
use App\Models\Observers\AccountingNumberObserver;
use App\Models\Observers\OrderItemNumberObserver;
use App\Models\Observers\OrderNumberObserver;
use App\Models\Observers\SaleNumberObserver;
use App\Observers\PublicationEmailObserver;
use App\Observers\ResearchSearchIndexObserver;
use Meilisearch\Client as MeilisearchClient;
use Illuminate\Pagination\Paginator;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Facades\Validator;
use Illuminate\Support\ServiceProvider;

class AppServiceProvider extends ServiceProvider
{
    /**
     * Register any application services.
     *
     * @return void
     */
    public function register()
    {
        // Laravel's atomic Filesystem::replace() can fail on Windows when two
        // workers compile the same Blade view concurrently. Keep the native
        // implementation on Linux and use a compatible fallback on Windows.
        if (DIRECTORY_SEPARATOR === '\\') {
            $this->app->singleton('files', fn () => new \App\Support\WindowsSafeFilesystem());
        }

        $this->app->bind(
            \App\Services\Research\Contracts\ResearchSearchEngine::class,
            \App\Services\Research\HybridResearchSearchEngine::class
        );
        $this->app->singleton(MeilisearchClient::class, fn () => new MeilisearchClient(
            config('scout.meilisearch.host'),
            config('scout.meilisearch.key')
        ));
    }

    /**
     * Bootstrap any application services.
     *
     * @return void
     */
    public function boot()
    {
        if (DIRECTORY_SEPARATOR === '\\') {
            $this->app['router']->prependMiddlewareToGroup(
                'web',
                \App\Http\Middleware\SerializeWindowsBladeCompilation::class
            );
        }

        Accounting::observe(AccountingNumberObserver::class);
        Order::observe(OrderNumberObserver::class);
        OrderItem::observe(OrderItemNumberObserver::class);
        Sale::observe(SaleNumberObserver::class);

        Job::observe(PublicationEmailObserver::class);
        ProfessionalProject::observe(PublicationEmailObserver::class);
        Startup::observe(PublicationEmailObserver::class);
        ResearchRecord::observe(PublicationEmailObserver::class);
        ResearchRecord::observe(ResearchSearchIndexObserver::class);

        // The public discovery shell is response middleware: controllers keep
        // rendering their normal SSR views and fragment requests are converted
        // to the shared JSON contract only after the view has been rendered.
        $this->app['router']->pushMiddlewareToGroup(
            'web',
            \App\Http\Middleware\PublicDiscoveryShellFragment::class
        );

        Validator::extend('check_price', function ($attribute, $value, $parameters, $validator) {
            return preg_match('/^\d*\.?\d*$/', $value);
        });


        Paginator::defaultView('pagination::default');
    }
}
