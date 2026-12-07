@foreach($items as $startup)
    <div class="col-12 col-md-6 col-lg-4 mt-24">
        <article class="bg-white rounded-24 p-20 h-100 d-flex flex-column">
            <div class="d-flex align-items-center">
                <div class="size-64 rounded-16 bg-gray-100 d-flex-center overflow-hidden">@if($startup->logo)<img src="{{ $startup->logo }}" class="img-cover w-100 h-100" alt="{{ $startup->name }}">@else<x-iconsax-bul-building-4 class="icons text-primary" width="32px" height="32px"/>@endif</div>
                <div class="ml-12"><h2 class="font-18 font-weight-bold"><a class="text-dark" href="/startups/{{ $startup->slug }}">{{ $startup->name }}</a></h2><div class="d-flex flex-wrap gap-8 mt-6"><span class="badge badge-primary">{{ trans('ecosystem.stage_'.$startup->stage) }}</span>@if($startup->sector)<span class="badge badge-gray">{{ $startup->sector }}</span>@endif</div></div>
            </div>
            <div class="font-14 text-gray-500 mt-16 mb-0 flex-grow-1"><x-expandable-text :text="$startup->tagline ?: strip_tags($startup->pitch)" /></div>
            <div class="ui-stat font-12 text-gray-500 mt-16"><x-iconsax-lin-location width="16px" height="16px" />{{ $startup->country ?: trans('ecosystem.global') }}</div>
            <div class="d-flex flex-wrap justify-content-between gap-8 border-top-gray-200 pt-16 mt-16 font-12 text-gray-500"><span class="ui-stat"><x-iconsax-lin-people width="16px" height="16px" />{{ $startup->active_members_count }} {{ trans('ecosystem.members') }}</span><span class="ui-stat"><x-iconsax-lin-folder-open width="16px" height="16px" />{{ $startup->public_projects_count }} {{ trans('ecosystem.projects') }}</span><span class="ui-stat"><x-iconsax-lin-briefcase width="16px" height="16px" />{{ $startup->open_jobs_count + $startup->open_missions_count }} {{ trans('ecosystem.opportunities') }}</span></div>
            <x-action-button tag="a" icon="eye" :label="trans('ecosystem.view_details')" href="/startups/{{ $startup->slug }}" class="btn btn-outline-primary btn-block mt-16" />
        </article>
    </div>
@endforeach
