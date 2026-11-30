#version 330

// Onda circular tátil que se expande suavemente toda vez que o cursor se move.

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform vec4 u_cursor;      // x, y, w, h em pixels (origem topo-esquerdo)
uniform vec4 u_prev_cursor;
uniform float u_cursor_time;

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec3 color = base.rgb;

    float duration = 0.45;
    float dt = u_time - u_cursor_time;

    if (u_cursor.z > 0.0 && u_cursor.w > 0.0 && dt >= 0.0 && dt < duration) {
        vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);
        vec2 center = u_cursor.xy + u_cursor.zw * 0.5;
        float jump = length(u_cursor.xy - u_prev_cursor.xy);

        float t = dt / duration;
        float maxRadius = mix(36.0, 95.0, clamp(jump / 200.0, 0.0, 1.0));
        float radius = mix(6.0, maxRadius, 1.0 - pow(1.0 - t, 2.5));

        float dist = length(px - center);
        float ring = exp(-pow((dist - radius) * 0.22, 2.0));
        float fade = (1.0 - t) * (1.0 - t);

        vec3 rippleColor = vec3(0.38, 0.72, 0.98);
        color += rippleColor * ring * fade * 0.35;
    }

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
