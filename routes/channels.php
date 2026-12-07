<?php

use Illuminate\Support\Facades\Broadcast;

/*
|--------------------------------------------------------------------------
| Broadcast Channels
|--------------------------------------------------------------------------
|
| Here you may register all of the event broadcasting channels that your
| application supports. The given channel authorization callbacks are
| used to check if an authenticated user can listen to the channel.
|
*/

Broadcast::channel('App.User.{id}', function ($user, $id) {
    return (int) $user->id === (int) $id;
});

Broadcast::channel('professional-conversation.{publicId}', function ($user, string $publicId) {
    return \App\Models\ProfessionalConversation::query()->where('public_id', $publicId)
        ->whereHas('participants', fn ($query) => $query->where('users.id', $user->id))->exists();
});

Broadcast::channel('professional-inbox.{username}', function ($user, string $username) {
    return hash_equals((string) $user->username, $username);
});
