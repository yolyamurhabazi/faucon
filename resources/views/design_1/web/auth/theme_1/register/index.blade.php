@extends('design_1.web.auth.theme_1.layout')

@section('page_content')
    @include('design_1.web.auth.theme_1.partials.register_form', [
        'authSurface' => 'page',
        'idPrefix' => 'page',
    ])
@endsection

@push('scripts_bottom')
    <script src="{{ getDesign1ScriptPath('forms') }}"></script>
@endpush
