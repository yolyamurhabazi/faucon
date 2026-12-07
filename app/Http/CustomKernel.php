<?php

namespace App\Http;

/**
 * Extension points reserved for installation-specific middleware.
 */
class CustomKernel
{
    public static function getGlobalMiddleware(): array
    {
        return [];
    }

    public static function getMiddlewareGroups(): array
    {
        return [
            'web' => [],
            'api' => [],
            'custom_group' => [],
        ];
    }

    public static function getRouteMiddleware(): array
    {
        return [];
    }
}
