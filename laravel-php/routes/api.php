<?php

use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\Route;

if (!class_exists('BenchUser', false)) {
    class BenchUser extends Model
    {
        protected $table = 'users';
        protected $hidden = ['password', 'remember_token'];
    }
}

Route::get('/version', fn () => response()->json(['laravel' => app()->version()]));
Route::get('/ping', fn () => response()->json(['ok' => true]));

Route::get('/users', function () {
    $users = BenchUser::query()->orderBy('id')->limit(10)->get();

    return response()->json($users);
});

Route::get('/users/{user}', function (int $user) {
    $model = BenchUser::query()->findOrFail($user);

    return response()->json($model);
});

Route::get('/users-summary', function () {
    $users = BenchUser::query()->orderBy('id')->limit(1000)->get();

    $counts = [];
    foreach ($users as $u) {
        $parts = explode('@', $u->email, 2);
        if (count($parts) === 2) {
            $domain = $parts[1];
            $counts[$domain] = ($counts[$domain] ?? 0) + 1;
        }
    }
    ksort($counts);

    $domains = [];
    foreach ($counts as $domain => $count) {
        $domains[] = ['domain' => $domain, 'count' => $count];
    }

    return response()->json([
        'total_users' => $users->count(),
        'domain_count' => count($domains),
        'domains' => $domains,
    ]);
});
