<?php

/**
 * Custom Admin Routes File
 * 
 * This file allows adding custom admin routes without modifying the main admin.php
 * Routes defined here will be loaded by the main admin routes file.
 */

use Illuminate\Support\Facades\Route;

// Get the admin panel prefix from the main application
$prefix = getAdminPanelUrlPrefix();

/**
 * Define your custom admin panel routes here
 * They will be automatically loaded alongside the main admin routes
 * 
 * All routes will be prefixed with your admin panel prefix 
 * and will have 'web' and 'admin' middleware applied automatically
 */

// Example of custom routes:
// 
// Route::group(['prefix' => 'custom-section'], function () {
//     Route::get('/', 'YourCustomController@index')->name('admin.custom.index');
//     Route::get('/create', 'YourCustomController@create')->name('admin.custom.create');
//     Route::post('/store', 'YourCustomController@store')->name('admin.custom.store');
//     Route::get('/{id}/edit', 'YourCustomController@edit')->name('admin.custom.edit');
//     Route::post('/{id}/update', 'YourCustomController@update')->name('admin.custom.update');
//     Route::get('/{id}/delete', 'YourCustomController@delete')->name('admin.custom.delete');
// });

// You can add as many route groups as needed

Route::group(['prefix' => 'professional'], function () {
    Route::get('/', 'ProfessionalEcosystemController@index');
    Route::post('/skills', 'ProfessionalEcosystemController@storeSkill');
    Route::post('/settings', 'ProfessionalEcosystemController@updateSettings');
    Route::post('/features', 'ProfessionalEcosystemController@toggleFeature');
    Route::post('/reports/{publicId}/moderate', 'ProfessionalEcosystemController@moderateReport');
    Route::post('/outcomes/{publicId}/verify', 'ProfessionalEcosystemController@verifyOutcome');
});

Route::group(['prefix' => 'research'], function () {
    Route::get('/', 'ResearchController@index');
    Route::post('/subjects', 'ResearchController@subject');
    Route::post('/records/{publicId}/decision', 'ResearchController@decision');
    Route::post('/settings', 'ResearchController@settings');
});

/**
 * To use these routes, you must have your controller in App\Http\Controllers\Admin namespace
 * or specify the complete namespace like:
 * 
 * Route::get('/custom-page', '\App\Http\Controllers\YourNamespace\YourController@method');
 */ 
