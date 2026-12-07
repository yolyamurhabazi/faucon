@foreach($records as $record)
<div class="col-12 col-md-6 col-xl-4 mt-20">
    <article class="bg-white rounded-24 p-20 h-100 d-flex flex-column border-gray-200">
        <div class="d-flex align-items-start justify-content-between gap-8">
            <span class="badge badge-primary">{{ trans('research.type_'.$record->type) }}</span>
            <span class="badge badge-{{ in_array($record->status,['withdrawn','retracted'])?'danger':'gray' }}">{{ trans('research.claim_'.$record->publication_claim) }}</span>
        </div>
        <a href="{{ $record->canonical_url }}" class="font-18 font-weight-bold text-dark mt-16 line-height-1-5">{{ $record->title }}</a>
        <div class="ui-stat font-12 text-gray-500 mt-8"><x-iconsax-lin-profile-2user width="16px" height="16px" />{{ $record->contributors->where('role','author')->take(3)->pluck('display_name')->implode(', ') }}@if($record->contributors->where('role','author')->count()>3) et al.@endif</div>
        <div class="font-13 text-gray-500 mt-12 flex-grow-1"><x-expandable-text :text="strip_tags((string) $record->abstract)" /></div>
        <div class="d-flex flex-wrap gap-6 mt-12">@foreach($record->subjects->take(3) as $subject)<span class="badge badge-gray">{{ $subject->title }} ({{ $subject->records_count ?? 0 }})</span>@endforeach</div>
        <div class="d-flex flex-wrap justify-content-between gap-8 mt-16 pt-16 border-top-gray-200 font-11 text-gray-500">
            <span class="ui-stat"><x-iconsax-lin-calendar width="15px" height="15px" />{{ optional($record->publication_date)->format('Y') ?: optional($record->published_at)->format('Y') }}</span>
            <span class="ui-stat"><x-iconsax-lin-eye width="15px" height="15px" />{{ number_format($record->views_count) }}</span><span class="ui-stat"><x-iconsax-lin-document-download width="15px" height="15px" />{{ number_format($record->downloads_count) }}</span><span class="ui-stat"><x-iconsax-lin-message-text width="15px" height="15px" />{{ number_format($record->comments_count) }}</span>
        </div>
        <x-action-button tag="a" icon="eye" :label="trans('research.view')" href="{{ $record->canonical_url }}" class="btn btn-outline-primary btn-block mt-14" />
    </article>
</div>
@endforeach
