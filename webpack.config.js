const path = require('path');

module.exports = {
    entry: {
        'js/hound.js': './internal/ui/assets/js/hound.js',
        'js/excluded_files.js': './internal/ui/assets/js/excluded_files.js',
    },
    devServer: {
        host: 'localhost',
        port: 6081,
        allowedOrigins: ['http://localhost:6080', 'http://127.0.0.1:6080', 'http://[::1]:6080'],
        devMiddleware: {
            publicPath: '/ui/',
        },
    },
    module: {
        rules: [
            {
                test: /\.js$/,
                exclude: /node_modules/,
                use: {
                    loader: "babel-loader"
                }
            },
        ]
    },
    output: {
        filename: '[name]',
        path: path.resolve(__dirname, 'internal/ui/dist_v1')
    }
};
