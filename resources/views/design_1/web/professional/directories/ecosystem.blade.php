@extends('design_1.web.layouts.app')

@push('meta')
    <meta name="description" content="{{ $pageDescription }}">
    <meta property="og:title" content="{{ $pageTitle }}">
    <meta property="og:description" content="{{ $pageDescription }}">
@endpush

@section('content')
    <main class="pb-120">
        <section class="bg-white py-72">
            <div class="container text-center">
                <span class="d-inline-flex-center py-8 px-16 rounded-8 border-primary bg-primary-20 font-12 text-primary">{{ trans('ecosystem.career_learning') }}</span>
                <h1 class="font-40 font-weight-bold text-dark mt-16">{{ $pageTitle }}</h1>
                <p class="font-16 text-gray-500 mt-12 mb-0">{{ $pageDescription }}</p>
            </div>
        </section>
        <section class="container mt-16">
            <div class="row">
                @foreach($items as $item)
                    <div class="col-12 col-md-6 col-lg-4 mt-24">
                        <a href="{{ $item['url'] }}" class="bg-white rounded-24 p-24 h-100 d-block">
                            <div class="d-flex-center size-56 rounded-16 bg-primary-20">@svg("iconsax-bul-{$item['icon']}", ['width' => '28px', 'height' => '28px', 'class' => 'icons text-primary'])</div>
                            <h2 class="font-20 font-weight-bold text-dark mt-20">{{ $item['title'] }}</h2>
                            <p class="font-14 text-gray-500 mt-8 mb-0">{{ trans('ecosystem.'.$item['key'].'_card_description') }}</p>
                            <div class="d-inline-flex align-items-center gap-6 font-14 text-primary mt-20">{{ trans('ecosystem.explore') }}<x-iconsax-lin-arrow-right width="18px" height="18px" /></div>
                        </a>
                    </div>
                @endforeach
            </div>
        </section>
    </main>
@endsection
