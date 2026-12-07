@props([
    'user' => null,
    'size' => 36,
    'alt' => null,
])

@php
    $allowedSizes = [24, 28, 32, 36, 40, 48, 56, 64];
    $safeSize = in_array((int) $size, $allowedSizes, true) ? (int) $size : 36;
    $name = $alt ?? ($user?->full_name ?? trans('update.user'));
    $source = $user ? $user->getAvatar($safeSize) : getDefaultAvatarPath();
@endphp

<span {{ $attributes->class(["ui-avatar ui-avatar--{$safeSize}"]) }}>
    <img src="{{ $source }}" width="{{ $safeSize }}" height="{{ $safeSize }}" alt="{{ $name }}" loading="lazy">
</span>
