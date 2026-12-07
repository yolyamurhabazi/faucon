@extends('design_1.panel.layouts.panel')

@section('content')
<div class="d-flex flex-wrap align-items-center justify-content-between gap-12">
    <div><h1 class="ui-module-heading font-24 font-weight-bold"><x-iconsax-lin-status-up width="26px" height="26px" />{{ trans('impact.my_goals') }}</h1><p class="font-13 text-gray-500 mt-4">{{ trans('impact.progress_explanation') }}</p></div>
    <x-action-button tag="a" icon="award" :label="trans('impact.evidence_passport')" href="/panel/professional/passport" class="btn btn-outline-primary" />
</div>

<div class="row">
    <div class="col-12 col-xl-5 mt-24">
        <div class="bg-white rounded-16 p-20">
            <h2 class="ui-module-heading font-18 font-weight-bold"><x-iconsax-lin-add-circle width="21px" height="21px" />{{ trans('impact.new_goal') }}</h2>
            <form action="/panel/professional/impact" method="post" class="mt-20">@csrf
                <div class="form-group"><label class="form-group-label">{{ trans('impact.goal_type') }}</label><select name="goal_type" class="form-control" required>@foreach(['career_job','freelance','promotion','entrepreneurship','research','career_change','other'] as $type)<option value="{{ $type }}">{{ trans('impact.goal_type_'.$type) }}</option>@endforeach</select></div>
                <div class="form-group"><label class="form-group-label">{{ trans('impact.goal_title') }}</label><input name="title" value="{{ old('title') }}" class="form-control" maxlength="180" placeholder="{{ trans('impact.goal_title_placeholder') }}" required></div>
                <div class="form-group"><label class="form-group-label">{{ trans('impact.target_role') }}</label><input name="target_role" value="{{ old('target_role') }}" class="form-control" maxlength="180"></div>
                <div class="form-group"><label class="form-group-label">{{ trans('impact.description') }}</label><textarea name="description" rows="3" class="form-control" maxlength="3000">{{ old('description') }}</textarea></div>
                <div class="row">
                    <div class="col-6"><div class="form-group"><label>{{ trans('impact.strategy') }}</label><select name="strategy" class="form-control">@foreach(['fastest','affordable','flexible','local_opportunity','remote'] as $strategy)<option value="{{ $strategy }}">{{ trans('impact.strategy_'.$strategy) }}</option>@endforeach</select></div></div>
                    <div class="col-6"><div class="form-group"><label>{{ trans('impact.work_arrangement') }}</label><select name="work_arrangement" class="form-control">@foreach(['any','on_site','remote','hybrid'] as $arrangement)<option value="{{ $arrangement }}">{{ trans('impact.arrangement_'.$arrangement) }}</option>@endforeach</select></div></div>
                </div>
                <div class="row">
                    <div class="col-4"><div class="form-group"><label>{{ trans('impact.weekly_hours') }}</label><input type="number" name="weekly_hours" value="{{ old('weekly_hours',5) }}" min="1" max="80" class="form-control" required></div></div>
                    <div class="col-4"><div class="form-group"><label>{{ trans('impact.target_country') }}</label><input name="target_country" value="{{ old('target_country') }}" maxlength="2" class="form-control" placeholder="ZA"></div></div>
                    <div class="col-4"><div class="form-group"><label>{{ trans('impact.target_date') }}</label><input type="date" name="target_date" value="{{ old('target_date') }}" min="{{ now()->toDateString() }}" class="form-control"></div></div>
                </div>
                <input type="hidden" name="preferred_language" value="{{ app()->getLocale() }}"><input type="hidden" name="currency" value="{{ auth()->user()->currency ?: currency(auth()->user()) }}">
                <div class="form-group"><label>{{ trans('impact.target_skills') }}</label><select name="skill_ids[]" class="form-control" multiple size="7" required>@foreach($skillCatalog as $skill)<option value="{{ $skill->id }}" @selected(in_array($skill->id, old('skill_ids',[])))>{{ $skill->title }}</option>@endforeach</select></div>
                <label class="d-flex align-items-start font-12 text-gray-600"><input type="checkbox" name="insights_enabled" value="1" checked><span class="ml-8">{{ trans('impact.insights_consent') }}</span></label>
                <x-action-button icon="status-up" :label="trans('impact.create_path')" class="btn btn-primary btn-block mt-20" />
            </form>
        </div>
    </div>
    <div class="col-12 col-xl-7 mt-24">
        <div class="bg-white rounded-16 p-20">
            <h2 class="ui-module-heading font-18 font-weight-bold"><x-iconsax-lin-flag width="21px" height="21px" />{{ trans('impact.my_goals') }}</h2>
            @forelse($goals as $goal)
                <a href="/panel/professional/impact/{{ $goal->public_id }}" class="d-block border-bottom-gray-200 py-16 text-dark">
                    <div class="d-flex align-items-start justify-content-between gap-12"><div><span class="badge badge-primary">{{ trans('impact.goal_type_'.$goal->goal_type) }}</span><h3 class="font-15 font-weight-bold mt-8">{{ $goal->title }}</h3><div class="font-11 text-gray-500 mt-4">{{ trans('impact.strategy_'.$goal->strategy) }} · {{ $goal->paths_count }} {{ trans('impact.itinerary') }}</div></div><strong class="font-18 text-primary">{{ $goal->progress }}%</strong></div>
                    <div class="progress mt-12"><div class="progress-bar bg-primary" style="width:{{ $goal->progress }}%"></div></div>
                </a>
            @empty<p class="font-13 text-gray-500 mt-16">{{ trans('impact.no_goals') }}</p>@endforelse
            <div class="mt-16">{{ $goals->links() }}</div>
        </div>
    </div>
</div>
@endsection
