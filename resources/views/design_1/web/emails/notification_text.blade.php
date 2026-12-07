{{ $notification['title'] }}

@if(!empty($notification['recipient_name']))
{{ trans('transactional_email.greeting', ['name' => $notification['recipient_name']]) }}

@endif
{{ $notification['message_text'] }}

@if(!empty($notification['content_title']) || !empty($notification['content_summary']))
{{ $notification['content_badge'] ?: $notification['category_label'] }}
{{ $notification['content_title'] }}
{{ $notification['content_summary'] }}
@foreach($notification['content_meta'] as $meta)
{{ $meta['label'] }}: {{ $meta['value'] }}
@endforeach

@endif
@foreach($notification['highlights'] as $highlight)
{{ $highlight['label'] }}: {{ $highlight['value'] }}
@endforeach

@if(!empty($notification['action_url']))
{{ $notification['action_label'] }}:
{{ $notification['action_url'] }}

@endif
{{ $notification['category_description'] }}

@if(!empty($notification['attachments']))
{{ trans('transactional_email.attachments_title') }}:
@foreach($notification['attachments'] as $attachment)
- {{ $attachment['name'] }} ({{ $attachment['size_label'] }})
@endforeach
{{ trans('transactional_email.attachments_security') }}

@endif
@if(!empty($notification['unsubscribe_url']))
{{ $notification['unsubscribe_reason'] }} {{ trans('transactional_email.unsubscribe') }}: {{ $notification['unsubscribe_url'] }}

@endif
{{ $generalSettings['site_name'] ?? config('app.name', 'FAUCON TECH') }} — {{ url('/') }}
