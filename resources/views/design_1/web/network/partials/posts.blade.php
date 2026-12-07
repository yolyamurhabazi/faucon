@php
    $blocks = collect($discoveryBlocks ?? []);
    $stableSeed = (string) ($feedSeed ?? 'feed');
    $blockIndex = 0;
    $nextInsertion = 3 + (abs(crc32($stableSeed.'|first-gap')) % 2);
@endphp

@foreach($posts as $post)
    @include('design_1.web.network.partials.post', ['post' => $post, 'videoMode' => $videos ?? false])

    @if(($loop->iteration === $nextInsertion) && $blocks->has($blockIndex))
        @include('design_1.web.network.partials.discovery_block', ['block' => $blocks->get($blockIndex)])
        @php
            $blockIndex++;
            $nextInsertion += 3 + (abs(crc32($stableSeed.'|gap|'.$blockIndex)) % 2);
        @endphp
    @endif
@endforeach
