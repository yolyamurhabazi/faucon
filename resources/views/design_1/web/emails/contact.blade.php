@extends('design_1.web.emails.layout')

@section('preheader', $notification['preheader'])

@section('body')
    <td valign="top" class="bodyContent" style="color:#42526b;font-size:15px;line-height:1.7;padding:40px 44px;text-align:left;">
        <p class="email-eyebrow" style="color:{{ $notification['accent_color'] }};">{{ $notification['category_label'] }}</p>
        <h1 class="h1">{{ $notification['title'] }}</h1>
        <p>{{ trans('transactional_email.greeting', ['name' => $contact->name]) }}</p>

        <div style="color:#42526b;font-size:15px;line-height:1.7;">{!! $notification['message_html'] !!}</div>

        <table role="presentation" class="email-button-table" cellpadding="0" cellspacing="0" border="0" align="center" style="margin-top:28px;">
            <tr>
                <td class="email-button-cell" align="center" style="background:{{ $notification['accent_color'] }};border-radius:10px;">
                    <a class="email-button" href="{{ $notification['action_url'] }}" target="_blank" rel="noopener" style="color:#ffffff;display:inline-block;font-size:15px;font-weight:700;line-height:20px;min-width:230px;padding:14px 24px;text-decoration:none;">
                        {{ $notification['action_label'] }}
                    </a>
                </td>
            </tr>
        </table>

        <div class="email-notice" style="background:#fafcff;border:1px solid #e9edf3;border-radius:12px;color:#62718a;font-size:13px;line-height:1.6;margin:24px 0 0;padding:16px 18px;">
            {{ $notification['category_description'] }}
        </div>
    </td>
@endsection
