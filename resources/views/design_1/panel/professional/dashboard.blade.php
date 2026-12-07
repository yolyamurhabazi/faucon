@extends('design_1.panel.layouts.panel')

@section('content')
    <div class="d-flex align-items-center justify-content-between">
        <div>
            <h1 class="ui-module-heading font-24 font-weight-bold"><x-iconsax-lin-category-2 width="26px" height="26px" />{{ trans('professional.professional_ecosystem') }}</h1>
            <p class="font-14 text-gray-500 mt-4">{{ trans('professional.profile_completion') }} · {{ $profile ? 75 : 20 }}%</p>
        </div>
        <div class="d-flex gap-8">@if(!empty(getFeaturesSettings('impact_goals')))<x-action-button tag="a" icon="status-up" :label="trans('impact.my_goal')" href="/panel/professional/impact" class="btn btn-primary" />@endif<x-action-button tag="a" icon="profile-2user" :label="trans('professional.portfolio')" href="/panel/professional/portfolio" class="btn btn-outline-primary" /></div>
    </div>

    @if($activeGoal)
        <a href="/panel/professional/impact/{{ $activeGoal->public_id }}" class="d-block bg-white rounded-16 p-20 mt-20 text-dark"><div class="d-flex align-items-center justify-content-between"><div><span class="badge badge-primary">{{ trans('impact.my_goal') }}</span><h2 class="font-18 font-weight-bold mt-8">{{ $activeGoal->title }}</h2><p class="font-11 text-gray-500 mt-4 mb-0">{{ $impactProgress['explanation'] }}</p></div><strong class="font-28 text-primary">{{ $impactProgress['score'] }}%</strong></div><div class="progress mt-14"><div class="progress-bar bg-primary" style="width:{{ $impactProgress['score'] }}%"></div></div></a>
    @endif

    <div class="row mt-4">
        @foreach(['skill_evidence', 'certifications', 'project_delivery', 'community'] as $dimension)
            <div class="col-6 col-lg-3 mt-16">
                <div class="bg-white rounded-16 p-16 h-100">
                    <span class="font-12 text-gray-500 text-capitalize">{{ str_replace('_', ' ', $dimension) }}</span>
                    <div class="font-24 font-weight-bold mt-8">{{ $reputation[$dimension] }}<span class="font-12 text-gray-500">/100</span></div>
                    <div class="progress mt-8"><div class="progress-bar bg-primary" style="width: {{ $reputation[$dimension] }}%"></div></div>
                </div>
            </div>
        @endforeach
    </div>

    <div class="row">
        <div class="col-12 col-xl-7 mt-24">
            <div class="bg-white rounded-16 p-20">
                <div class="d-flex justify-content-between"><h3 class="ui-module-heading font-16 font-weight-bold"><x-iconsax-lin-briefcase width="19px" height="19px" />{{ trans('professional.job_matches') }}</h3><x-action-button tag="a" icon="eye" :label="trans('public.view_all')" href="/jobs" compact class="font-12 text-primary" icon-size="16" /></div>
                @forelse($jobMatches as $job)
                    <div class="border-bottom-gray-200 py-16">
                        <div class="d-flex align-items-center justify-content-between">
                            <div><a href="{{ $job->getUrl() }}" class="font-14 font-weight-bold text-dark">{{ $job->title }}</a><div class="font-12 text-gray-500 mt-4">{{ $job->work_arrangement }}</div></div>
                            <span class="badge badge-primary">{{ $job->match['score'] }}%</span>
                        </div>
                        <div class="d-flex gap-12 mt-8 font-10 text-gray-500">
                            <span>{{ trans('professional.skills') }} {{ $job->match['components']['skills'] }}/45</span>
                            <span>{{ trans('professional.reputation') }} {{ $job->match['components']['evidence'] }}/20</span>
                        </div>
                    </div>
                @empty
                    <p class="font-14 text-gray-500 mt-16">{{ trans('panel.no_result') }}</p>
                @endforelse
            </div>
        </div>
        <div class="col-12 col-xl-5 mt-24">
            <div class="bg-white rounded-16 p-20">
                <h3 class="ui-module-heading font-16 font-weight-bold"><x-iconsax-lin-award width="19px" height="19px" />{{ trans('professional.skills') }}</h3>
                @forelse($skills as $skill)
                    <div class="mt-16"><div class="d-flex justify-content-between"><span class="font-13">{{ $skill->title }}</span><span class="font-12 text-gray-500">{{ $skill->pivot->progress }}%</span></div><div class="progress mt-6"><div class="progress-bar bg-success" style="width:{{ $skill->pivot->progress }}%"></div></div></div>
                @empty
                    <a href="/panel/professional/portfolio" class="btn btn-outline-primary btn-block mt-16">{{ trans('professional.skill_added') }}</a>
                @endforelse
            </div>
        </div>
    </div>

    <div class="row mt-8">
        @foreach([[trans('professional.missions'), $missionsCount, '/panel/freelance'], [trans('professional.services'), $servicesCount, '/panel/freelance'], [trans('professional.contracts'), $contractsCount, '/panel/freelance'], [trans('professional.startups'), $startupsCount, '/panel/startups']] as [$title,$count,$url])
            <div class="col-6 col-lg-3 mt-16"><a href="{{ $url }}" class="d-block bg-white rounded-16 p-20 text-dark"><div class="font-24 font-weight-bold">{{ $count }}</div><div class="font-13 text-gray-500 mt-4">{{ $title }}</div></a></div>
        @endforeach
    </div>
@endsection
