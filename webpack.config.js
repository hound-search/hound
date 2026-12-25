const path = require("path");
const CopyPlugin = require("copy-webpack-plugin");

module.exports = {
    entry: {
        "js/hound.js": "./internal/ui/src/hound.js",
        "js/excluded_files.js": "./internal/ui/src/excluded_files.js",
    },
    devServer: {
        host: "localhost",
        port: 6081,
        allowedOrigins: [
            "http://localhost:6080",
            "http://127.0.0.1:6080",
            "http://[::1]:6080",
        ],
        static: false,
    },
    module: {
        rules: [
            {
                test: /\.js$/,
                exclude: /node_modules/,
                use: {
                    loader: "babel-loader",
                },
            },
        ],
    },
    plugins: [
        new CopyPlugin({
            patterns: [{ from: "internal/ui/static", to: "." }],
        }),
    ],
    output: {
        filename: "[name]",
        path: path.resolve(__dirname, "internal/ui/dist_v1"),
        clean: true,
    },
};
