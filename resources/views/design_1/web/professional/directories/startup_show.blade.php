@extends('design_1.web.layouts.app')

@push('meta')
    <meta name="description" content="{{ Str::limit(strip_tags($pageDescription), 160) }}">
    <meta property="og:title" content="{{ $startup->name }}">
    <meta property="og:description" content="{{ Str::limit(strip_tags($pageDescription), 180) }}">
    @if($startup->cover_image)<meta property="og:image" content="{{ url($startup->cover_image) }}">@endif
@endpush

@section('content')
    <main class="container py-64">
        <section class="bg-white rounded-24 overflow-hidden">
            @if($startup->cover_image)<div style="height: 240px"><img src="{{ $startup->cover_image }}" class="img-cover w-100 h-100" alt="{{ $startup->name }}"></div>@endif
            <div class="p-24 p-lg-32">
                <div class="d-flex flex-column flex-md-row align-items-md-center justify-content-between">
                    <div class="d-flex align-items-center"><div class="size-80 rounded-20 bg-gray-100 d-flex-center overflow-hidden">@if($startup->logo)<img src="{{ $startup->logo }}" class="img-cover w-100 h-100" alt="{{ $startup->name }}">@else<x-iconsax-bul-building-4 class="icons text-primary" width="40px" height="40px"/>@endif</div><div class="ml-16"><h1 class="font-32 font-weight-bold">{{ $startup->name }}</h1><p class="font-15 text-gray-500 mt-6 mb-0">{{ $startup->tagline }}</p></div></div>
                    <div class="d-flex flex-wrap gap-8 mt-20 mt-md-0"><x-action-button icon="share" :label="trans('ecosystem.share')" type="button" class="btn btn-outline-primary" data-native-share data-title="{{ $startup->name }}" data-url="{{ url('/startups/'.$startup->slug) }}" />@auth<form action="/panel/professional/follow/startup/{{ $startup->public_id }}" method="post" data-ajax data-ajax-toggle-target=".js-startup-follow" data-ajax-optimistic>@csrf<x-action-button icon="user-add" :label="trans('ecosystem.follow')" class="js-startup-follow btn btn-outline-primary" /></form>@if(auth()->id() !== $startup->owner_id)<form action="/panel/professional/messages/start/{{ $startup->owner_id }}" method="post" data-ajax data-ajax-redirect>@csrf<x-action-button icon="messages" :label="trans('ecosystem.contact')" class="btn btn-primary" /></form>@endif @else<x-action-button tag="a" icon="user-add" :label="trans('ecosystem.sign_in_to_interact')" href="/login" class="btn btn-primary" />@endauth</div>
                </div>
                <div class="d-flex flex-wrap gap-8 mt-20"><span class="badge badge-primary">{{ trans('ecosystem.stage_'.$startup->stage) }}</span>@if($startup->sector)<span class="badge badge-gray">{{ $startup->sector }}</span>@endif @if($startup->country)<span class="badge badge-gray">{{ $startup->country }}</span>@endif</div>
            </div>
        </section>

        <div class="row">
            <div class="col-12 col-lg-8 mt-24">
                <section class="bg-white rounded-24 p-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-document-text width="22px" height="22px" />{{ trans('ecosystem.pitch') }}</h2><div class="text-gray-500 mt-14">{!! nl2br(e($startup->pitch)) !!}</div></section>
                @if(!empty($startup->traction))<section class="bg-white rounded-24 p-24 mt-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-status-up width="22px" height="22px" />{{ trans('ecosystem.traction') }}</h2><div class="row">@foreach($startup->traction as $label => $value)<div class="col-6 col-md-4 mt-16"><div class="bg-gray-100 rounded-12 p-16"><div class="font-12 text-gray-500">{{ Str::headline($label) }}</div><div class="font-20 font-weight-bold mt-4">{{ $value }}</div></div></div>@endforeach</div></section>@endif
                <section class="bg-white rounded-24 p-24 mt-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-folder-open width="22px" height="22px" />{{ trans('ecosystem.projects') }}</h2><div class="row">@forelse($startup->projects as $project)<div class="col-12 col-md-6 mt-16"><a href="/projects/{{ $project->slug }}" class="d-block border-gray-200 rounded-12 p-16"><h3 class="font-16 text-dark">{{ $project->title }}</h3><p class="font-12 text-gray-500 mt-8 mb-0">{{ Str::limit($project->summary, 100) }}</p><span class="ui-stat font-12 text-primary mt-8"><x-iconsax-lin-eye width="15px" height="15px" />{{ trans('ecosystem.view_details') }}</span></a></div>@empty<p class="text-gray-500 mt-16 ml-16">{{ trans('ecosystem.no_public_projects') }}</p>@endforelse</div></section>
                <section class="bg-white rounded-24 p-24 mt-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-briefcase width="22px" height="22px" />{{ trans('ecosystem.opportunities') }}</h2>@foreach($startup->jobs as $job)<a href="/jobs/{{ $job->slug }}" class="d-flex justify-content-between border-bottom-gray-200 py-14"><span class="ui-stat text-dark"><x-iconsax-lin-briefcase width="17px" height="17px" />{{ $job->title }}</span><span class="text-primary">{{ trans('ecosystem.job') }}</span></a>@endforeach @foreach($startup->missions as $mission)<div class="d-flex justify-content-between border-bottom-gray-200 py-14"><span class="ui-stat text-dark"><x-iconsax-lin-task-square width="17px" height="17px" />{{ $mission->title }}</span><span class="text-primary">{{ trans('ecosystem.mission') }}</span></div>@endforeach @if($startup->jobs->isEmpty() && $startup->missions->isEmpty())<p class="text-gray-500 mt-16">{{ trans('ecosystem.no_opportunities') }}</p>@endif</section>
            </div>
            <aside class="col-12 col-lg-4 mt-24">
                <section class="bg-white rounded-24 p-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-people width="22px" height="22px" />{{ trans('ecosystem.team') }}</h2>@foreach($startup->members as $member)<a href="{{ $member->professionalProfile ? '/portfolio/'.$member->professionalProfile->slug : '#' }}" class="d-flex align-items-center mt-16"><x-user-avatar :user="$member" :size="40" /><div class="ml-10"><div class="font-14 text-dark">{{ $member->full_name }}</div><div class="font-11 text-gray-500">{{ $member->pivot->title ?: trans('ecosystem.'.$member->pivot->role) }}</div></div></a>@endforeach</section>
                <section class="bg-white rounded-24 p-24 mt-24"><h2 class="ui-module-heading font-20 font-weight-bold"><x-iconsax-lin-flag width="22px" height="22px" />{{ trans('ecosystem.milestones') }}</h2>@foreach($startup->milestones as $milestone)<div class="mt-16"><div class="d-flex justify-content-between"><span class="ui-stat font-14 text-dark"><x-iconsax-lin-tick-circle width="17px" height="17px" />{{ $milestone->title }}</span><span class="badge badge-gray">{{ trans('ecosystem.milestone_'.$milestone->status) }}</span></div>@if($milestone->target_date)<div class="ui-stat font-11 text-gray-500 mt-4"><x-iconsax-lin-calendar width="14px" height="14px" />{{ $milestone->target_date }}</div>@endif</div>@endforeach</section>
                @if($startup->website)<x-action-button tag="a" icon="global" :label="trans('ecosystem.website')" href="{{ $startup->website }}" target="_blank" rel="noopener noreferrer" class="btn btn-outline-primary btn-block mt-16" />@endif
                @if($startup->pitch_visibility === 'public' && $startup->pitch_deck)<x-action-button tag="a" icon="document" :label="trans('ecosystem.pitch_deck')" href="{{ $startup->pitch_deck }}" target="_blank" rel="noopener noreferrer" class="btn btn-outline-primary btn-block mt-8" />@endif
            </aside>
        </div>
    </main>
@endsection

@push('scripts_bottom')
@endpush
