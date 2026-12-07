@inject('money', 'App\Services\Professional\MoneyService')
@foreach($items as $profile)
    @php($package = $directories->startingPackage($profile))
    <div class="col-12 col-md-6 col-lg-4 mt-24">
        <article class="bg-white rounded-24 p-20 h-100 d-flex flex-column">
            <div class="d-flex align-items-center"><img src="{{ $profile->user->getAvatar(80) }}" class="size-64 rounded-circle img-cover" alt="{{ $profile->user->full_name }}"><div class="ml-12"><h2 class="font-18 font-weight-bold"><a href="/portfolio/{{ $profile->slug }}?source=search" class="text-dark">{{ $profile->user->full_name }}</a></h2><div class="font-13 text-primary mt-4">{{ $profile->professional_title }}</div></div></div>
            <div class="d-flex flex-wrap gap-8 mt-14"><span class="badge badge-success d-inline-flex align-items-center gap-4"><x-iconsax-lin-tick-circle width="14px" height="14px" />{{ trans('professional.'.$profile->availability) }}</span>@if($profile->location)<span class="badge badge-gray d-inline-flex align-items-center gap-4"><x-iconsax-lin-location width="14px" height="14px" />{{ $profile->location }}</span>@endif</div>
            <div class="font-13 text-gray-500 mt-14 mb-0 flex-grow-1"><x-expandable-text :text="strip_tags($profile->summary)" /></div>
            <div class="d-flex flex-wrap gap-6 mt-14">@foreach($profile->user->professionalSkills->take(4) as $skill)<span class="badge badge-gray">{{ $skill->title }}</span>@endforeach</div>
            <div class="d-flex flex-wrap justify-content-between gap-8 border-top-gray-200 pt-14 mt-16 font-12 text-gray-500"><span class="d-inline-flex flex-wrap gap-8"><span class="ui-stat"><x-iconsax-lin-folder-open width="15px" height="15px" />{{ $profile->public_projects_count }}</span><span class="ui-stat"><x-iconsax-lin-award width="15px" height="15px" />{{ $profile->certificates_count }}</span><span class="ui-stat"><x-iconsax-lin-briefcase width="15px" height="15px" />{{ $profile->published_services_count }}</span></span><span class="ui-stat"><x-iconsax-lin-wallet-2 width="15px" height="15px" />@if($package){{ trans('ecosystem.from') }} {{ number_format($money->fromMinor($package->price_minor, $package->currency), $money->decimals($package->currency)) }} {{ $package->currency }}@else{{ trans('ecosystem.on_request') }}@endif</span></div>
            <x-action-button tag="a" icon="eye" :label="trans('ecosystem.view_profile')" href="/portfolio/{{ $profile->slug }}?source=search" class="btn btn-outline-primary btn-block mt-16" />
        </article>
    </div>
@endforeach
