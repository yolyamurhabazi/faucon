@extends('design_1.panel.layouts.panel')
@section('content')
<section>
    <h1 class="font-24 font-weight-bold">{{ trans('social.analytics') }}</h1>
    <p class="font-13 text-gray-500 mt-4">{{ trans('social.last_30_days') }}</p>
    <div class="row">
        @foreach(['posts'=>'total_posts','impressions'=>'impressions','unique_reach'=>'unique_reach','video_views'=>'video_views','watch_seconds'=>'watch_time','average_watch_seconds'=>'average_watch_time','completion_rate'=>'completion_rate','engagement_rate'=>'engagement_rate'] as $key=>$label)
            <div class="col-6 col-lg-3 mt-16"><div class="bg-white rounded-16 p-20 h-100"><div class="font-12 text-gray-500">{{ trans('social.'.$label) }}</div><div class="font-24 font-weight-bold mt-8">{{ number_format($totals[$key], is_float($totals[$key]) ? 1 : 0) }}@if(in_array($key,['watch_seconds','average_watch_seconds']))s@elseif(in_array($key,['completion_rate','engagement_rate']))%@endif</div></div></div>
        @endforeach
    </div>
    <div class="row">
        <div class="col-12 col-lg-8 mt-20"><div class="bg-white rounded-16 p-20 h-100"><h3 class="font-16">{{ trans('social.retention') }}</h3>@foreach($retention as $milestone=>$rate)<div class="mt-16"><div class="d-flex justify-content-between font-12"><span>{{ $milestone }}%</span><strong>{{ $rate }}%</strong></div><div class="progress mt-6" style="height:8px"><div class="progress-bar" style="width:{{ min(100,$rate) }}%"></div></div></div>@endforeach</div></div>
        <div class="col-12 col-lg-4 mt-20"><div class="bg-white rounded-16 p-20 h-100"><h3 class="font-16">{{ trans('social.sources') }}</h3>@forelse($sources as $source)<div class="d-flex justify-content-between mt-12"><span class="text-capitalize">{{ $source->source }}</span><strong>{{ number_format($source->total) }}</strong></div>@empty<p class="text-gray-500 mt-16">{{ trans('social.no_analytics') }}</p>@endforelse</div></div>
    </div>
    <div class="bg-white rounded-16 p-20 mt-20 table-responsive"><table class="table"><thead><tr><th>{{ trans('social.publication') }}</th><th>{{ trans('social.impressions') }}</th><th>{{ trans('social.video_views') }}</th><th>{{ trans('social.watch_time') }}</th><th>{{ trans('social.like') }}</th><th>{{ trans('social.comments') }}</th><th>{{ trans('social.share') }}</th></tr></thead><tbody>@foreach($posts as $post)<tr><td><a href="/network/posts/{{ $post->public_id }}">{{ Str::limit($post->body,70) ?: trans('social.publication') }}</a></td><td>{{ $post->period_impressions_count }}</td><td>{{ $post->period_video_views_count }}</td><td>{{ number_format($post->period_watch_seconds ?: 0) }}s</td><td>{{ $post->period_reactions_count }}</td><td>{{ $post->period_comments_count }}</td><td>{{ $post->period_shares_count }}</td></tr>@endforeach</tbody></table>{{ $posts->links() }}</div>
</section>
@endsection
