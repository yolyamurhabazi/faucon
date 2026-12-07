<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Redis;
use Throwable;

class CheckRedisRuntime extends Command
{
    protected $signature = 'modernization:redis-check {--force : Check Redis even when REDIS_RUNTIME is disabled}';

    protected $description = 'Validate isolated Redis connections and distributed locks before runtime activation';

    public function handle(): int
    {
        if (!config('modernization.redis.runtime_enabled') && !$this->option('force')) {
            $this->components->info('Redis runtime is disabled; file/sync fallbacks remain active.');

            return self::SUCCESS;
        }

        $probe = 'modernization:probe:'.app()->environment().':'.bin2hex(random_bytes(8));

        try {
            foreach (['default', 'cache', 'queue', 'session', 'locks'] as $connection) {
                $redis = Redis::connection($connection);
                $redis->setex($probe.':'.$connection, 15, $connection);

                if ($redis->get($probe.':'.$connection) !== $connection) {
                    throw new \RuntimeException("Redis connection [{$connection}] failed its read-after-write probe.");
                }

                $redis->del($probe.':'.$connection);
                $this->components->task("Redis connection [{$connection}]", fn () => true);
            }

            $lock = Cache::store('redis')->lock($probe.':lock', 10);

            if (!$lock->get()) {
                throw new \RuntimeException('The distributed lock probe could not acquire its lock.');
            }

            $lock->release();
            $this->components->info('Redis is ready for a staged activation.');

            return self::SUCCESS;
        } catch (Throwable $exception) {
            $this->components->error('Redis is not ready: '.$exception->getMessage());

            return self::FAILURE;
        }
    }
}
