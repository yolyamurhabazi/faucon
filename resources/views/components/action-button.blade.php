@props([
    'icon',
    'label',
    'count' => null,
    'countClass' => '',
    'active' => null,
    'variant' => 'default',
    'compact' => false,
    'tag' => 'button',
    'type' => 'submit',
    'href' => null,
    'iconSize' => 20,
])

@php
    $icons = [
        'heart' => 'iconsax-lin-heart',
        'like-1' => 'iconsax-lin-like-1',
        'lovely' => 'iconsax-lin-lovely',
        'lamp' => 'iconsax-lin-lamp',
        'message-text' => 'iconsax-lin-message-text',
        'messages' => 'iconsax-lin-messages',
        'send-2' => 'iconsax-lin-send-2',
        'bookmark' => 'iconsax-lin-bookmark',
        'share' => 'iconsax-lin-share',
        'document-copy' => 'iconsax-lin-document-copy',
        'repeat' => 'iconsax-lin-repeat',
        'user-add' => 'iconsax-lin-user-add',
        'eye' => 'iconsax-lin-eye',
        'edit-2' => 'iconsax-lin-edit-2',
        'trash' => 'iconsax-lin-trash',
        'flag' => 'iconsax-lin-flag',
        'more' => 'iconsax-lin-more',
        'link-21' => 'iconsax-lin-link-21',
        'gallery-add' => 'iconsax-lin-gallery-add',
        'video' => 'iconsax-lin-video',
        'document' => 'iconsax-lin-document',
        'chart' => 'iconsax-lin-chart',
        'play' => 'iconsax-lin-play',
        'close-circle' => 'iconsax-lin-close-circle',
        'search-normal' => 'iconsax-lin-search-normal',
        'refresh' => 'iconsax-lin-refresh',
        'filter-search' => 'iconsax-lin-filter-search',
        'book-1' => 'iconsax-lin-book-1',
        'archive-book' => 'iconsax-lin-archive-book',
        'briefcase' => 'iconsax-lin-briefcase',
        'building-4' => 'iconsax-lin-building-4',
        'folder-open' => 'iconsax-lin-folder-open',
        'profile-2user' => 'iconsax-lin-profile-2user',
        'people' => 'iconsax-lin-people',
        'location' => 'iconsax-lin-location',
        'calendar' => 'iconsax-lin-calendar',
        'document-download' => 'iconsax-lin-document-download',
        'global' => 'iconsax-lin-global',
        'teacher' => 'iconsax-lin-teacher',
        'status-up' => 'iconsax-lin-status-up',
        'award' => 'iconsax-lin-award',
        'code' => 'iconsax-lin-code',
        'add-circle' => 'iconsax-lin-add-circle',
        'tick-circle' => 'iconsax-lin-tick-circle',
        'emoji-happy' => 'iconsax-lin-emoji-happy',
    ];

    $iconName = $icons[$icon] ?? $icons['more'];
    $feature = getFeaturesSettings('ui_action_icons_v2');
    $iconsEnabled = $feature === null || !empty($feature);
    $classes = [
        'ui-action',
        'ui-action--compact' => $compact,
        'ui-action--danger' => $variant === 'danger',
        'is-active' => $active === true,
    ];
    $common = [
        'aria-label' => $label,
        'title' => $compact ? $label : null,
        'aria-pressed' => $attributes->has('aria-pressed') || $active === null ? null : ($active ? 'true' : 'false'),
    ];
@endphp

@if($tag === 'a')
    <a {{ $attributes->class($classes)->merge(array_filter($common + ['href' => $href], fn ($value) => $value !== null)) }}>
        @if($iconsEnabled)@svg($iconName, ['width' => $iconSize.'px', 'height' => $iconSize.'px', 'class' => 'ui-action__icon icons'])@endif
        <span class="ui-action__label">{{ $label }}</span>
        @if($count !== null)<span class="ui-action__count {{ $countClass }}">{{ $count }}</span>@endif
    </a>
@else
    <button {{ $attributes->class($classes)->merge(array_filter($common + ['type' => $type], fn ($value) => $value !== null)) }}>
        @if($iconsEnabled)@svg($iconName, ['width' => $iconSize.'px', 'height' => $iconSize.'px', 'class' => 'ui-action__icon icons'])@endif
        <span class="ui-action__label">{{ $label }}</span>
        @if($count !== null)<span class="ui-action__count {{ $countClass }}">{{ $count }}</span>@endif
    </button>
@endif
