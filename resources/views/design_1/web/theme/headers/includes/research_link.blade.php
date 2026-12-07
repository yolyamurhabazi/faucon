@if(!empty(getFeaturesSettings('research_repository')))
    <a href="{{ url('/research') }}" class="d-inline-flex align-items-center gap-6 text-dark"><x-iconsax-lin-archive-book class="icons text-primary" width="18px" height="18px" />{{ trans('research.nav_title') }}</a>
@endif
