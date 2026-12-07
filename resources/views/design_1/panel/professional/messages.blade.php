@extends('design_1.panel.layouts.panel')

@section('content')
    <div class="bg-white rounded-16 overflow-hidden">
        <div class="row no-gutters" style="min-height:560px">
            <aside class="col-12 col-md-4 border-right-gray-200 p-16">
                <h3 class="font-16 font-weight-bold d-flex align-items-center gap-8"><x-iconsax-lin-messages width="22px" height="22px" class="text-primary" />{{ trans('professional.messages') }}</h3>
                @forelse($conversations as $conversation)
                    @php($otherParticipant = $conversation->participants->firstWhere('id', '!=', auth()->id()))
                    <a href="/panel/professional/messages/{{ $conversation->public_id }}" class="d-block p-12 rounded-8 mt-8 {{ $activeConversation && $activeConversation->id === $conversation->id ? 'bg-gray-100' : '' }}">
                        <div class="d-flex align-items-center"><x-user-avatar :user="$otherParticipant" :size="36" /><div class="ml-8 min-width-0"><div class="font-13 font-weight-bold text-dark text-truncate">{{ $conversation->title ?: $conversation->participants->where('id', '!=', auth()->id())->pluck('full_name')->join(', ') }}</div><div class="font-11 text-gray-500 mt-3 text-truncate">{{ optional($conversation->messages->first())->body }}</div></div></div>
                    </a>
                @empty
                    <p class="text-gray-500 mt-20">{{ trans('professional.no_conversations') }}</p>
                @endforelse
            </aside>

            <section class="col-12 col-md-8 d-flex flex-column">
                @if($activeConversation)
                    <div id="professional-messages-stream" class="flex-1 p-20" style="max-height:480px;overflow:auto" aria-live="polite">
                        @foreach($activeConversation->messages as $message)
                            @include('design_1.panel.professional.partials.message', compact('message'))
                        @endforeach
                    </div>
                    <form action="/panel/professional/messages/{{ $activeConversation->public_id }}" method="post" class="p-16 border-top-gray-200 d-flex align-items-center gap-8" data-ajax data-ajax-append="#professional-messages-stream" data-ajax-scroll-target="#professional-messages-stream" data-ajax-reset>
                        @csrf
                        <input name="body" class="form-control" maxlength="10000" placeholder="{{ trans('professional.write_message') }}" required autocomplete="off">
                        <x-action-button icon="send-2" :label="trans('public.send')" compact class="btn btn-primary" />
                    </form>
                @else
                    <div class="d-flex-center flex-1 text-gray-500">{{ trans('professional.select_conversation') }}</div>
                @endif
            </section>
        </div>
    </div>
@endsection

@push('scripts_bottom')
    <script>document.getElementById('professional-messages-stream')?.scrollTo(0, document.getElementById('professional-messages-stream').scrollHeight);</script>
@endpush
