<?php

namespace App\Providers;

use Illuminate\Foundation\Support\Providers\RouteServiceProvider as ServiceProvider;
use Illuminate\Routing\RouteCollection;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Facades\Schema;

class RouteServiceProvider extends ServiceProvider
{
    /**
     * This namespace is applied to your controller routes.
     *
     * In addition, it is set as the URL generator's root namespace.
     *
     * @var string
     */
    protected $namespace = 'App\Http\Controllers';
    protected $api_namespace = 'App\Http\Controllers\Api';


    /**
     * The path to the "home" route for your application.
     *
     * @var string
     */
    public const HOME = '/';

    /**
     * Define your route model bindings, pattern filters, etc.
     *
     * @return void
     */
    public function boot()
    {
        //

        parent::boot();
    }

    /**
     * Define the routes for the application.
     *
     * @return void
     */
    public function map()
    {
        // Do not load route files that depend on application settings until a
        // fresh installation has created the settings table. Structural route
        // commands intentionally remain independent from the legacy database
        // so the migration inventory can be reproduced during an outage.
        $artisanCommand = $_SERVER['argv'][1] ?? '';
        $structuralRouteCommand = filter_var(env('LMS_ROUTE_INVENTORY', false), FILTER_VALIDATE_BOOL)
            || (app()->runningInConsole() && in_array($artisanCommand, ['route:list', 'route:cache', 'route:clear'], true));
        if (!$structuralRouteCommand && !Schema::hasTable('settings')) {
            return;
        }

        $this->mapApiRoutes();

        $this->mapWebRoutes();

        $this->mapAdminRoutes();

        $this->mapPanelRoutes();

        $this->removeCommercialLicenseRoutes();

        //
    }

    /**
     * Define the "web" routes for the application.
     *
     * These routes all receive session state, CSRF protection, etc.
     *
     * @return void
     */
    protected function mapWebRoutes()
    {
        Route::middleware('web')
            ->namespace($this->namespace)
            ->group(base_path('routes/web.php'));
    }

    /**
     * Define the "api" routes for the application.
     *
     * These routes are typically stateless.
     *
     * @return void
     */
    protected function mapApiRoutes()
    {
        Route::prefix('api')
            ->middleware('api')
            ->namespace($this->api_namespace)
            ->group(base_path('routes/api.php'));

    }

    /**
     * Define the "admin" routes for the application.
     *
     * These routes are typically stateless.
     *
     * @return void
     */
    protected function mapAdminRoutes()
    {
        Route::namespace($this->namespace)
            ->group(base_path('routes/admin.php'));
    }

    protected function mapPanelRoutes()
    {
        Route::middleware('web')
            ->namespace($this->namespace)
            ->group(base_path('routes/panel.php'));
    }

    /**
     * Remove legacy activation endpoints registered by the protected admin
     * route file. Product activation is not part of the educational edition.
     */
    protected function removeCommercialLicenseRoutes(): void
    {
        $licenseControllers = [
            'App\\Http\\Controllers\\Admin\\LicensesController',
            'App\\Http\\Controllers\\Admin\\PluginLicenseController',
            'App\\Http\\Controllers\\Admin\\ThemeBuilderLicenseController',
            'App\\Http\\Controllers\\Admin\\MobileAppLicenseController',
        ];

        $routes = new RouteCollection();

        foreach (Route::getRoutes()->getRoutes() as $route) {
            $controller = explode('@', $route->getActionName())[0];

            if (!in_array($controller, $licenseControllers, true)) {
                $routes->add($route);
            }
        }

        Route::setRoutes($routes);
    }
}
