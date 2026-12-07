@extends('design_1.web.auth.theme_1.layout')

@section('page_content')
    @include('design_1.web.auth.theme_1.partials.reset_password_form', [
        'authSurface' => 'page',
        'idPrefix' => 'page',
        'passwordReset' => ['email' => request()->get('email'), 'token' => $token],
    ])
@endsection
