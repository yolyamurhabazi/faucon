{{ $notification['title'] }}

{{ trans('transactional_email.greeting', ['name' => $contact->name]) }}

{{ $notification['message_text'] }}

{{ $notification['action_label'] }}:
{{ $notification['action_url'] }}

{{ $notification['category_description'] }}

{{ $generalSettings['site_name'] ?? config('app.name', 'FAUCON TECH') }} — {{ url('/') }}
