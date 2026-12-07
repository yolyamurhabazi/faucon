@php
    $messengerUser = auth()->user();
    $messengerOverlayEnabled = $messengerUser
        && !empty(getFeaturesSettings('professional_messaging'))
        && \App\Support\ReactModules::enabled('react_messaging')
        && $messengerUser->can('panel_professional_messages');
@endphp

@if($messengerOverlayEnabled)
    <div id="react-messenger-overlay"></div>
    <script id="react-messenger-overlay-data" type="application/json">{!! json_encode([
        'username' => $messengerUser->username,
        'realtime' => [
            'enabled' => !empty(getFeaturesSettings('social_realtime')),
            'pollingSeconds' => (int) app(\App\Services\Professional\ProfessionalSettingsService::class)->get('social.polling_seconds', 15),
        ],
        'labels' => [
            'title' => trans('professional.messages'),
            'search' => trans('professional.search_messenger'),
            'all' => trans('professional.all_conversations'),
            'unread' => trans('professional.unread_conversations'),
            'groups' => trans('professional.group_conversations'),
            'archived' => trans('professional.archived_conversations'),
            'noConversations' => trans('professional.no_conversations'),
            'selectConversation' => trans('professional.select_conversation'),
            'selectConversationHint' => trans('professional.select_conversation_hint'),
            'writeMessage' => trans('professional.write_message'),
            'send' => trans('public.send'),
            'loadOlder' => trans('social.load_more'),
            'reply' => trans('public.reply'),
            'loading' => trans('professional.loading_messenger'),
            'retry' => trans('professional.retry'),
            'more' => trans('professional.more_options'),
            'expand' => trans('professional.expand_messenger'),
            'reduce' => trans('professional.reduce_messenger'),
            'close' => trans('public.close'),
            'newConversation' => trans('professional.new_conversation'),
            'markAllRead' => trans('professional.mark_all_read'),
            'filters' => trans('professional.conversation_filters'),
            'startDiscussion' => trans('professional.start_discussion'),
            'viewAll' => trans('professional.view_all_messenger'),
            'loadMoreConversations' => trans('professional.load_more_conversations'),
            'back' => trans('professional.back_to_conversations'),
            'professionalConversation' => trans('professional.professional_conversation'),
            'mute' => trans('professional.mute_conversation'),
            'unmute' => trans('professional.unmute_conversation'),
            'archive' => trans('professional.archive_conversation'),
            'unarchive' => trans('professional.unarchive_conversation'),
            'searchConversation' => trans('professional.search_conversation'),
            'conversationInfo' => trans('professional.conversation_information'),
            'noResults' => trans('professional.no_results'),
            'sharedContent' => trans('professional.shared_content'),
            'sharedFilesAvailable' => trans('professional.shared_files_available'),
            'noSharedContent' => trans('professional.no_shared_content'),
            'privacy' => trans('professional.privacy_and_support'),
            'searchPeople' => trans('professional.search_people'),
        ],
    ], JSON_HEX_TAG | JSON_HEX_APOS | JSON_HEX_AMP | JSON_HEX_QUOT | JSON_UNESCAPED_UNICODE) !!}</script>

    @push('scripts_bottom')
        @vite('resources/js/messenger/app.ts')
    @endpush
@endif
