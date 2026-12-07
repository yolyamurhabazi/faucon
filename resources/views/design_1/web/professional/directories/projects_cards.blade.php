@foreach($items as $project)
    @php($origin = $directories->projectOrigin($project))
    <div class="col-12 col-md-6 col-lg-4 mt-24">
        <article class="bg-white rounded-24 overflow-hidden h-100 d-flex flex-column">
            <a href="/projects/{{ $project->slug }}" class="d-block bg-gray-100" style="height: 180px">@if($project->cover_image)<img src="{{ $project->cover_image }}" class="img-cover w-100 h-100" alt="{{ $project->title }}">@else<div class="d-flex-center w-100 h-100"><x-iconsax-bul-folder-open class="icons text-primary" width="48px" height="48px"/></div>@endif</a>
            <div class="p-20 d-flex flex-column flex-grow-1">
                <div class="d-flex justify-content-between align-items-center"><span class="badge badge-{{ $origin === 'startup' ? 'primary' : ($origin === 'freelance' ? 'success' : 'gray') }}">{{ trans('ecosystem.origin_'.$origin) }}</span>@if($project->looking_for_collaborators)<span class="ui-stat font-11 text-primary"><x-iconsax-lin-people width="15px" height="15px" />{{ trans('ecosystem.seeking_collaborators') }}</span>@endif</div>
                <h2 class="font-18 font-weight-bold mt-12"><a class="text-dark" href="/projects/{{ $project->slug }}">{{ $project->title }}</a></h2>
                <div class="font-13 text-gray-500 mt-8 mb-0 flex-grow-1"><x-expandable-text :text="$project->summary ?: strip_tags($project->description)" /></div>
                <div class="d-flex flex-wrap gap-6 mt-12">@foreach($project->skills->take(3) as $skill)<span class="badge badge-gray">{{ $skill->title }}</span>@endforeach</div>
                <div class="d-flex align-items-center justify-content-between border-top-gray-200 pt-14 mt-16 font-12 text-gray-500"><span class="d-inline-flex align-items-center gap-6"><x-user-avatar :user="$project->owner" :size="28" />{{ $project->owner->full_name }}</span><span class="d-inline-flex align-items-center gap-8"><span class="ui-stat"><x-iconsax-lin-heart width="15px" height="15px" />{{ $project->reactions_count }}</span><span class="ui-stat"><x-iconsax-lin-message-text width="15px" height="15px" />{{ $project->comments_count }}</span><span class="ui-stat"><x-iconsax-lin-people width="15px" height="15px" />{{ $project->members_count }}</span></span></div>
                <x-action-button tag="a" icon="eye" :label="trans('ecosystem.view_details')" href="/projects/{{ $project->slug }}" class="btn btn-outline-primary btn-block mt-14" />
            </div>
        </article>
    </div>
@endforeach
