<?php

use Illuminate\Support\Facades\Route;

Route::prefix('v2')->namespace('V2')->group(function () {
    Route::get('/research', 'ResearchController@index');
    Route::get('/research/subjects', 'ResearchController@subjects');
    Route::get('/research/authors/{publicId}', 'ResearchController@author');
    Route::get('/research/{publicId}/references', 'ResearchController@references');
    Route::get('/research/{publicId}/citations/{format}', 'ResearchController@citation');
    Route::get('/research/{publicId}', 'ResearchController@show');
    Route::get('/credentials/{publicId}', 'ImpactController@credential');
    Route::get('/skills', 'ProfessionalController@skills');
    Route::get('/profiles', 'ProfessionalController@profiles');
    Route::get('/freelancers', 'ProfessionalController@freelancers');
    Route::get('/profiles/{publicId}', 'ProfessionalController@profile');
    Route::get('/jobs', 'ProfessionalController@jobs');
    Route::get('/projects', 'ProfessionalController@projects');
    Route::get('/projects/{publicId}', 'ProfessionalController@project');
    Route::get('/feed', 'ProfessionalController@feed');
    Route::get('/feed/videos', 'ProfessionalController@feedVideos');
    Route::get('/posts', 'ProfessionalController@posts');
    Route::get('/posts/{publicId}', 'ProfessionalController@post');
    Route::get('/freelance/missions', 'ProfessionalController@missions');
    Route::get('/freelance/services', 'ProfessionalController@services');
    Route::get('/startups', 'ProfessionalController@startups');
    Route::get('/startups/{publicId}', 'ProfessionalController@startup');
    Route::get('/matches', 'ProfessionalController@matches')->middleware('api.auth');
    Route::middleware(['api.auth', 'throttle:60,1'])->group(function () {
        Route::post('/research', 'AuthenticatedResearchController@store');
        Route::put('/research/{publicId}', 'AuthenticatedResearchController@update');
        Route::post('/research/{publicId}/submit', 'AuthenticatedResearchController@submit');
        Route::post('/research/{publicId}/versions', 'AuthenticatedResearchController@version');
        Route::post('/research/{publicId}/files', 'AuthenticatedResearchController@file');
        Route::get('/me/skills', 'AuthenticatedProfessionalController@meSkills');
        Route::get('/impact/goals', 'AuthenticatedImpactController@goals');
        Route::post('/impact/goals', 'AuthenticatedImpactController@storeGoal');
        Route::get('/impact/goals/{publicId}', 'AuthenticatedImpactController@showGoal');
        Route::put('/impact/goals/{publicId}', 'AuthenticatedImpactController@updateGoal');
        Route::post('/impact/goals/{publicId}/paths', 'AuthenticatedImpactController@generatePath');
        Route::patch('/impact/paths/{pathPublicId}/steps/{stepPublicId}', 'AuthenticatedImpactController@updateStep');
        Route::post('/impact/goals/{publicId}/outcomes', 'AuthenticatedImpactController@storeOutcome');
        Route::get('/evidences', 'AuthenticatedImpactController@passport');
        Route::get('/credentials', 'AuthenticatedImpactController@passport');
        Route::put('/me/profile', 'AuthenticatedProfessionalController@updateProfile');
        Route::post('/projects', 'AuthenticatedProfessionalController@storeProject');
        Route::post('/posts', 'AuthenticatedSocialController@store');
        Route::put('/posts/{publicId}', 'AuthenticatedSocialController@update');
        Route::post('/posts/{publicId}/publish', 'AuthenticatedSocialController@publish');
        Route::delete('/posts/{publicId}', 'AuthenticatedSocialController@destroy');
        Route::post('/posts/{publicId}/reactions', 'AuthenticatedSocialController@react');
        Route::post('/posts/{publicId}/comments', 'AuthenticatedSocialController@comment');
        Route::post('/comments/{commentId}/reactions', 'AuthenticatedSocialController@reactComment');
        Route::post('/posts/{publicId}/bookmark', 'AuthenticatedSocialController@bookmark');
        Route::post('/posts/{publicId}/shares', 'AuthenticatedSocialController@share');
        Route::post('/posts/{publicId}/votes', 'AuthenticatedSocialController@vote');
        Route::post('/posts/{publicId}/reports', 'AuthenticatedSocialController@report');
        Route::post('/social/impressions/batch', 'AuthenticatedSocialController@impressions');
        Route::post('/social/video-progress/batch', 'AuthenticatedSocialController@videoProgress');
        Route::get('/me/social-analytics', 'AuthenticatedSocialController@analytics');
        Route::post('/media/uploads', 'AuthenticatedSocialController@createUpload')->middleware('throttle:30,1');
        Route::get('/media/uploads/{publicId}', 'AuthenticatedSocialController@uploadStatus');
        Route::post('/media/uploads/{publicId}/parts', 'AuthenticatedSocialController@uploadPart')->middleware('throttle:240,1');
        Route::post('/media/uploads/{publicId}/complete', 'AuthenticatedSocialController@completeUpload');
        Route::delete('/media/uploads/{publicId}', 'AuthenticatedSocialController@abortUpload');
        Route::post('/jobs/{slug}/applications', 'AuthenticatedProfessionalController@applyToJob');
        Route::post('/freelance/missions/{publicId}/proposals', 'AuthenticatedProfessionalController@propose');
        Route::get('/conversations', 'AuthenticatedProfessionalController@conversations');
        Route::get('/conversations/{publicId}/messages', 'AuthenticatedProfessionalController@messages');
        Route::post('/conversations/{publicId}/messages', 'AuthenticatedProfessionalController@sendMessage');
        Route::get('/payments', 'AuthenticatedProfessionalController@payments');
        Route::post('/payments/{contractPublicId}/intent', 'AuthenticatedProfessionalController@createPaymentIntent');
        Route::get('/payouts', 'AuthenticatedProfessionalController@payouts');
        Route::post('/disputes/{contractPublicId}', 'AuthenticatedProfessionalController@openDispute');
    });
});

/*
|--------------------------------------------------------------------------
| API Routes
|--------------------------------------------------------------------------
|
| Here is where you can register API routes for your application. These
| routes are loaded by the RouteServiceProvider within a group which
| is assigned the "api" middleware group. Enjoy building your API!
|
*/


Route::group(['prefix' => '/development'], function () {

    Route::get('/', function () {
        return response()->json([
            'code' => 200,
            'message' => 'OK, API test'
        ]);
    });

    Route::middleware('api') ->group(base_path('routes/api/auth.php'));

    Route::namespace('Web')->group(base_path('routes/api/guest.php'));

    Route::prefix('panel')->namespace('Panel')->group(base_path('routes/api/user.php'));

    Route::group(['namespace' => 'Config', 'middleware' => []], function () {
        Route::get('/config', ['uses' => 'ConfigController@list']);
        Route::get('/config/register/{type}', ['uses' => 'ConfigController@getRegisterConfig']);
    });

    Route::prefix('instructor')->middleware(['api.auth', 'api.level-access:teacher'])->namespace('Instructor')->group(base_path('routes/api/instructor.php'));




});
