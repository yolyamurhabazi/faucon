@extends('design_1.panel.layouts.panel')

@php($pageTitle = $pageTitle ?? trans('professional.professional_ecosystem'))

@push('scripts_top')
    @inertiaHead
    @viteReactRefresh
    @vite('resources/js/inertia/app.tsx')
@endpush

@section('content')
    @inertia
@endsection
