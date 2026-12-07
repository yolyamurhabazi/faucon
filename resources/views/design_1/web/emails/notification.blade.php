@extends('design_1.web.emails.layout')

@section('preheader', $notification['preheader'])

@section('body')
    <td valign="top" class="bodyContent" style="color:#42526b;font-size:15px;line-height:1.7;padding:40px 44px;text-align:left;">
        <p class="email-eyebrow" style="color:{{ $notification['accent_color'] }};">
            {{ $notification['category_label'] }}
        </p>
        <h1 class="h1">{{ $notification['title'] }}</h1>

        @if(!empty($notification['recipient_name']))
            <p>{{ trans('transactional_email.greeting', ['name' => $notification['recipient_name']]) }}</p>
        @endif

        <div style="color:#42526b;font-size:15px;line-height:1.7;">
            {!! $notification['message_html'] !!}
        </div>

        @if(!empty($notification['content_title']) || !empty($notification['content_summary']) || !empty($notification['content_image']))
            @php
                $emailContentImage = $notification['content_image']['url'] ?? null;
                if (!empty($notification['content_image']['path']) && isset($message)) {
                    $emailContentImage = $message->embed($notification['content_image']['path']);
                }
            @endphp
            <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:26px 0;background:#ffffff;border:1px solid #e2e8f0;border-radius:14px;overflow:hidden;">
                @if(!empty($emailContentImage))
                    <tr>
                        <td style="padding:0;background:{{ $notification['soft_background'] }};">
                            <img src="{{ $emailContentImage }}" width="550" alt="{{ $notification['content_image']['alt'] }}" style="display:block;width:100%;max-width:550px;max-height:300px;object-fit:cover;">
                        </td>
                    </tr>
                @else
                    <tr>
                        <td align="center" style="padding:24px;background:{{ $notification['soft_background'] }};color:{{ $notification['accent_color'] }};font-size:30px;font-weight:800;letter-spacing:1px;">
                            {{ $notification['content_icon'] ?: mb_substr($notification['content_badge'] ?: $notification['category_label'], 0, 1) }}
                        </td>
                    </tr>
                @endif
                <tr>
                    <td style="padding:22px 24px;">
                        @if(!empty($notification['content_badge']))
                            <div style="color:{{ $notification['accent_color'] }};font-size:11px;font-weight:800;letter-spacing:.8px;margin-bottom:7px;text-transform:uppercase;">
                                {{ $notification['content_badge'] }}
                            </div>
                        @endif
                        @if(!empty($notification['content_title']))
                            <div style="color:#0e2145;font-size:19px;font-weight:800;line-height:1.35;margin-bottom:9px;">
                                {{ $notification['content_title'] }}
                            </div>
                        @endif
                        @if(!empty($notification['content_summary']))
                            <div style="color:#52627a;font-size:14px;line-height:1.65;">
                                {{ $notification['content_summary'] }}
                            </div>
                        @endif

                        @if(!empty($notification['content_meta']))
                            <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin-top:16px;border-top:1px solid #edf1f5;">
                                @foreach($notification['content_meta'] as $meta)
                                    <tr>
                                        <td style="padding:9px 8px 0 0;color:#718096;font-size:12px;font-weight:700;width:38%;">{{ $meta['label'] }}</td>
                                        <td style="padding:9px 0 0;color:#23395d;font-size:12px;font-weight:700;">{{ $meta['value'] }}</td>
                                    </tr>
                                @endforeach
                            </table>
                        @endif
                    </td>
                </tr>
            </table>
        @endif

        @if(!empty($notification['highlights']))
            <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="margin:24px 0;background:{{ $notification['soft_background'] }};border:1px solid {{ $notification['accent_color'] }}33;border-radius:12px;">
                @foreach($notification['highlights'] as $highlight)
                    <tr>
                        <td style="padding:{{ $loop->first ? '16px 18px 8px' : ($loop->last ? '8px 18px 16px' : '8px 18px') }};color:#62718a;font-size:12px;font-weight:700;text-transform:uppercase;letter-spacing:.5px;">
                            {{ $highlight['label'] }}
                        </td>
                        <td align="right" style="padding:{{ $loop->first ? '16px 18px 8px' : ($loop->last ? '8px 18px 16px' : '8px 18px') }};color:#0e2145;font-size:14px;font-weight:700;">
                            {{ $highlight['value'] }}
                        </td>
                    </tr>
                @endforeach
            </table>
        @endif

        @if(!empty($notification['action_url']))
            <table role="presentation" class="email-button-table" cellpadding="0" cellspacing="0" border="0" align="center" style="margin-top:28px;">
                <tr>
                    <td class="email-button-cell" align="center" style="background:{{ $notification['accent_color'] }};border-radius:10px;">
                        <a class="email-button" href="{{ $notification['action_url'] }}" target="_blank" rel="noopener" style="color:#ffffff;display:inline-block;font-size:15px;font-weight:700;line-height:20px;min-width:230px;padding:14px 24px;text-decoration:none;">
                            {{ $notification['action_label'] }}
                        </a>
                    </td>
                </tr>
            </table>

            <div class="email-divider" style="border-top:1px solid #e9edf3;margin:26px 0;"></div>
            <p class="email-fallback" style="color:#718096;font-size:12px;line-height:1.6;">
                {{ trans('transactional_email.link_fallback') }}<br>
                <a href="{{ $notification['action_url'] }}" target="_blank" rel="noopener" style="color:#0170ff;word-break:break-all;">{{ $notification['action_url'] }}</a>
            </p>
        @endif

        @if(!empty($notification['attachments']))
            <div style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;margin:22px 0;padding:16px 18px;">
                <div style="color:#0e2145;font-size:13px;font-weight:800;margin-bottom:9px;">{{ trans('transactional_email.attachments_title') }}</div>
                @foreach($notification['attachments'] as $attachment)
                    <div style="color:#52627a;font-size:12px;line-height:1.7;word-break:break-word;">
                        &#128206; {{ $attachment['name'] }} · {{ $attachment['size_label'] }}
                    </div>
                @endforeach
                <div style="color:#718096;font-size:11px;line-height:1.55;margin-top:8px;">{{ trans('transactional_email.attachments_security') }}</div>
            </div>
        @endif

        <div class="email-notice" style="background:#fafcff;border:1px solid #e9edf3;border-radius:12px;color:#62718a;font-size:13px;line-height:1.6;margin:24px 0 0;padding:16px 18px;">
            {{ $notification['category_description'] }}
        </div>
    </td>
@endsection

@if(!empty($notification['unsubscribe_url']))
    @section('cancel')
        <div style="margin-bottom:12px;">
            {{ $notification['unsubscribe_reason'] }}
            <a href="{{ $notification['unsubscribe_url'] }}" target="_blank" rel="noopener">{{ trans('transactional_email.unsubscribe') }}</a>
        </div>
    @endsection
@endif
